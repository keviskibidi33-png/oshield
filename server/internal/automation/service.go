package automation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/smtp"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ozyshield/ozyshield-server/internal/coolify"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-server/internal/knowledge"
	"github.com/ozyshield/ozyshield-server/internal/notify"
)

// ErrAlreadyRunning indicates an automation execution is still in progress.
var ErrAlreadyRunning = errors.New("automation is already running")

var (
	numberedFindingRe  = regexp.MustCompile(`^\d+[.)]\s+\S`)
	headingLineRe      = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
	findingTitleRe     = regexp.MustCompile(`(?i)(?:hallazgo|finding)`)
	findingMarkerRe    = regexp.MustCompile(`(?i)(?:^|\s|\*\*)(?:h-\d+\b|hallazgo\s*(?:#|n[°o]|\d)|finding\s*(?:#|\d))`)
	criticalNegationRe = regexp.MustCompile(`(?i)\b(?:no\s+es\s+cr[ií]tic[oa]s?|no\s+cr[ií]tic[oa]s?|not\s+critical)\b`)
	criticalFindingRe  = regexp.MustCompile(`(?i)\b(?:cr[ií]tic[oa]s?|critical|severidad\s+alta|high\s+severity|cve-\d{4}-\d+)\b`)
)

// SMTPConfig holds optional outbound email settings for automation reports.
type SMTPConfig struct {
	Host string
	Port string
	User string
	Pass string
	From string
}

// Service schedules and executes read-only AI audits and stores their reports.
type Service struct {
	Store     db.Store
	Assistant engine.Assistant
	Notifier  notify.Notifier
	Knowledge *knowledge.Store
	SMTP      SMTPConfig
	Coolify   *coolify.Client
	Now       func() time.Time

	mu      sync.Mutex
	running map[string]bool
	tickMu  sync.Mutex
}

// NewService constructs an automation scheduler service.
func NewService(store db.Store, assistant engine.Assistant, notifier notify.Notifier, kb *knowledge.Store, smtp SMTPConfig) *Service {
	if notifier == nil {
		notifier = notify.NoopNotifier{}
	}
	return &Service{
		Store:     store,
		Assistant: assistant,
		Notifier:  notifier,
		Knowledge: kb,
		SMTP:      smtp,
		Now:       func() time.Time { return time.Now().UTC() },
		running:   make(map[string]bool),
	}
}

// Start runs the scheduler loop until ctx is canceled.
func (s *Service) Start(ctx context.Context) {
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		_ = s.RunDue(ctx)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.RunDue(ctx)
			}
		}
	}()
}

// RunDue claims and executes all enabled automations whose next run is due.
func (s *Service) RunDue(ctx context.Context) error {
	if !s.tickMu.TryLock() {
		return nil
	}
	defer s.tickMu.Unlock()
	now := s.Now().UTC()
	autos, err := s.Store.ListAutomations(ctx)
	if err != nil {
		return err
	}
	for _, auto := range autos {
		if !auto.Enabled || auto.NextRunAt == nil || auto.NextRunAt.After(now) {
			continue
		}
		next, err := NextRun(auto.Schedule, auto.Timezone, now)
		if err != nil {
			slog.Warn("automation schedule invalid", "automation_id", auto.ID, "error", err)
			continue
		}
		if !s.begin(auto.ID) {
			continue
		}
		claimed, err := s.Store.ClaimDueAutomation(ctx, auto.ID, now, next)
		if err != nil || !claimed {
			s.end(auto.ID)
			continue
		}
		_ = s.execute(ctx, auto, "schedule")
		s.end(auto.ID)
	}
	return nil
}

// RunNow executes an automation immediately, separate from its scheduled next run.
func (s *Service) RunNow(ctx context.Context, id string) error {
	if !s.begin(id) {
		return ErrAlreadyRunning
	}
	defer s.end(id)
	auto, found, err := s.Store.GetAutomation(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return errors.New("automation not found")
	}
	return s.execute(ctx, auto, "manual")
}

func (s *Service) begin(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[id] {
		return false
	}
	s.running[id] = true
	return true
}

func (s *Service) end(id string) {
	s.mu.Lock()
	delete(s.running, id)
	s.mu.Unlock()
}

func (s *Service) execute(ctx context.Context, auto db.Automation, trigger string) error {
	started := s.Now().UTC()
	run := db.AutomationRun{
		ID:           randomID("run"),
		AutomationID: auto.ID,
		Trigger:      trigger,
		Status:       "running",
		StartedAt:    started,
		CreatedAt:    started,
	}
	if err := s.Store.CreateAutomationRun(ctx, run); err != nil {
		return err
	}
	_ = s.Store.UpdateAutomationRunState(ctx, auto.ID, nil, nil, "running", "")

	snap := engine.BuildInfrastructureSnapshot(ctx, s.Store, auto.ScopeNodeID)
	extraContext := ""
	if s.Coolify != nil {
		if apps, err := s.Coolify.ListApplications(ctx); err == nil {
			out := make([]engine.SnapCoolifyApp, 0, len(apps))
			for _, app := range apps {
				out = append(out, engine.SnapCoolifyApp{
					UUID: app.UUID, Name: app.Name, Status: app.Status, BuildPack: app.BuildPack,
					FQDN: app.FQDN, UpdatedAt: app.UpdatedAt, LastOnlineAt: app.LastOnlineAt, ContainerPresent: app.ContainerPresent,
				})
			}
			snap.CoolifyApps = out
			if raw, err := json.Marshal(out); err == nil {
				extraContext = "<COOLIFY_APPS>\n" + string(raw) + "\n</COOLIFY_APPS>"
			}
		}
	}
	var refs []string
	if s.Knowledge != nil {
		query := auto.Prompt + " " + strings.Join(snapshotTerms(snap), " ")
		for _, doc := range s.Knowledge.Search(query, 3) {
			refs = append(refs, knowledge.ReferenceSnippet(doc, 1400))
		}
	}
	instruction := buildInstruction(auto)
	reply, err := s.Assistant.Chat(ctx, engine.ChatRequest{
		Message:             instruction,
		Lang:                "es",
		Model:               auto.Model,
		IncludeIncidentPlan: true,
		ReferenceDocs:       refs,
		ExtraContext:        extraContext,
		Snapshot:            snap,
	})
	completed := s.Now().UTC()
	if err != nil {
		run.Status = "failed"
		run.Error = truncate(err.Error(), 500)
		run.CompletedAt = &completed
		_ = s.Store.UpdateAutomationRun(ctx, run)
		_ = s.Store.UpdateAutomationRunState(ctx, auto.ID, nil, &completed, "failed", run.Error)
		s.audit(ctx, auto.ID, "automation.run_failed", run.ID, map[string]string{"error": run.Error})
		return err
	}
	report := strings.TrimSpace(reply.Reply)
	if report == "" {
		report = "La automatización finalizó sin contenido en el informe."
	}
	if reply.Provider == "heuristic" {
		report = "Nota de certeza: el modelo de IA no respondió o no está configurado; este informe se generó con reglas deterministas sobre telemetría en vivo. Los estados de nodos y contenedores son verificados; las alertas abiertas requieren confirmación antes de remediar.\n\n" + report
	}
	run.Status = "completed"
	run.Report = truncate(report, 60000)
	run.Summary = truncate(report, 700)
	run.Findings = countFindings(report)
	run.CriticalFindings = countCriticalFindings(report)
	run.CompletedAt = &completed
	if err := s.Store.UpdateAutomationRun(ctx, run); err != nil {
		return err
	}
	_ = s.Store.UpdateAutomationRunState(ctx, auto.ID, nil, &completed, "completed", "")
	s.audit(ctx, auto.ID, "automation.run_completed", run.ID, map[string]string{
		"findings":          fmt.Sprintf("%d", run.Findings),
		"critical_findings": fmt.Sprintf("%d", run.CriticalFindings),
	})
	s.deliver(ctx, auto, run)
	return nil
}

func buildInstruction(auto db.Automation) string {
	return fmt.Sprintf(`Ejecuta esta auditoría programada de OzyShield en modo SOLO LECTURA.
Genera un informe claro en español con secciones: Resumen ejecutivo, Hallazgos por nodo/proyecto, Auditoría reciente, Riesgos y Recomendaciones.
Incluye datos concretos del snapshot real (métricas, contenedores, VMs, almacenamiento, eventos de auditoría y runbooks si aplican).
Distingue hechos verificados en telemetría de hipótesis no confirmadas; no presentes alertas sin verificar como diagnóstico seguro.
Agrupa eventos repetidos por nodo y firma; no repitas el mismo incidente. Si no hay incidentes activos verificados, dilo claramente y no inventes hallazgos críticos.
No ejecutes acciones ni inventes datos. Si recomiendas una corrección, indícala como propuesta que requiere aprobación HITL.
Do NOT use Unicode emojis anywhere in your response.
Tarea programada: %s`, auto.Prompt)
}

func snapshotTerms(snap engine.InfrastructureSnapshot) []string {
	var out []string
	for _, inc := range snap.ActiveIncidents {
		out = append(out, inc.Kind, inc.Service, inc.Resource)
	}
	for _, node := range snap.Nodes {
		out = append(out, node.OS, node.Mode)
		for svc := range node.Services {
			out = append(out, svc)
		}
		if node.Telemetry != nil && node.Telemetry.Docker != nil {
			out = append(out, "docker")
		}
		if node.Telemetry != nil && node.Telemetry.PVE != nil {
			out = append(out, "proxmox")
		}
	}
	return out
}

func countFindings(report string) int {
	return len(reportFindingLines(report))
}

func countCriticalFindings(report string) int {
	lines := reportFindingLines(report)
	if len(lines) == 0 {
		lines = []string{report}
	}
	count := 0
	for _, line := range lines {
		if criticalFindingRe.MatchString(criticalNegationRe.ReplaceAllString(line, "")) {
			count++
		}
	}
	return count
}

func reportFindingLines(report string) []string {
	lines := strings.Split(report, "\n")
	var sectionFindings []string
	inFindingsSection := false
	sectionLevel := 0
	hasHeading := false
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if m := headingLineRe.FindStringSubmatch(trimmed); len(m) == 3 {
			hasHeading = true
			level := len(m[1])
			isFindingHeading := findingTitleRe.MatchString(m[2])
			if inFindingsSection && level <= sectionLevel {
				inFindingsSection = false
			}
			if isFindingHeading && !inFindingsSection {
				inFindingsSection = true
				sectionLevel = level
			}
			continue
		}
		if inFindingsSection && isListItem(trimmed) {
			sectionFindings = append(sectionFindings, trimmed)
		}
	}
	if len(sectionFindings) > 0 {
		return sectionFindings
	}
	var marked []string
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if isListItem(trimmed) && findingMarkerRe.MatchString(trimmed) {
			marked = append(marked, trimmed)
		}
	}
	if len(marked) > 0 {
		return marked
	}
	if hasHeading {
		return nil
	}
	var allListItems []string
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if isListItem(trimmed) {
			allListItems = append(allListItems, trimmed)
		}
	}
	return allListItems
}

func isListItem(trimmed string) bool {
	return strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "• ") || numberedFindingRe.MatchString(trimmed)
}

func (s *Service) deliver(ctx context.Context, auto db.Automation, run db.AutomationRun) {
	if auto.NotifyPush {
		if tokens, err := s.Store.ListOwnerFCMTokens(ctx); err == nil && len(tokens) > 0 {
			if err := s.Notifier.SendEvent(ctx, tokens, "automation", run.ID); err != nil {
				slog.Warn("automation push delivery failed", "automation_id", auto.ID, "error", err)
			}
		}
	}
	if auto.NotifyEmail && strings.TrimSpace(auto.EmailTo) != "" {
		if err := s.sendEmail(auto, run); err != nil {
			slog.Warn("automation email delivery failed", "automation_id", auto.ID, "error", err)
		}
	}
}

func (s *Service) sendEmail(auto db.Automation, run db.AutomationRun) error {
	if strings.TrimSpace(s.SMTP.Host) == "" || strings.TrimSpace(s.SMTP.From) == "" {
		return errors.New("smtp not configured")
	}
	to := strings.TrimSpace(auto.EmailTo)
	if strings.ContainsAny(to, "\r\n,;") || !strings.Contains(to, "@") {
		return errors.New("invalid recipient")
	}
	subject := sanitizeHeader("OzyShield - Informe: " + auto.Name)
	port := strings.TrimSpace(s.SMTP.Port)
	if port == "" {
		port = "587"
	}
	addr := s.SMTP.Host + ":" + port
	var auth smtp.Auth
	if s.SMTP.User != "" {
		auth = smtp.PlainAuth("", s.SMTP.User, s.SMTP.Pass, s.SMTP.Host)
	}
	body := run.Report
	if len(body) > 40000 {
		body = body[:40000] + "\n\n[Informe truncado]"
	}
	msg := strings.Join([]string{
		"From: " + s.SMTP.From,
		"To: " + to,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")
	return smtp.SendMail(addr, auth, s.SMTP.From, []string{to}, []byte(msg))
}

func (s *Service) audit(ctx context.Context, automationID, event, runID string, details map[string]string) {
	_ = s.Store.AppendAudit(ctx, db.AuditEntry{
		ActorType:  "automation",
		ActorID:    automationID,
		Event:      event,
		TargetType: "automation_run",
		TargetID:   runID,
		Details:    details,
	})
}

func sanitizeHeader(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")), " ")
}

func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := s[:max]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "..."
}

func randomID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buf)
}
