package automation

import (
	"context"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
)

type stubAssistant struct{}

func (stubAssistant) Chat(_ context.Context, req engine.ChatRequest) (engine.ChatReply, error) {
	return engine.ChatReply{Reply: "Informe de auditoría: todo estable. Hallazgo crítico: revisar disco.", HealthStatus: "warning", PreventiveTips: []string{"Revisar disco"}}, nil
}

func TestCountFindingsIgnoresBlankAndNarrativeLines(t *testing.T) {
	report := "Nota de certeza: sin hallazgos confirmados.\n\nTodo en orden: 2/2 nodos en línea y 0 incidentes activos.\n"
	if got := countFindings(report); got != 0 {
		t.Fatalf("expected 0 findings for clean narrative report, got %d", got)
	}
	listReport := "## Hallazgos\n- Uno\n- Dos\n1. Tres\n"
	if got := countFindings(listReport); got != 3 {
		t.Fatalf("expected 3 findings for bullet/numbered list, got %d", got)
	}
	sectionReport := "## 1. Resumen\n- Dato de contexto\n- Otro dato\n## 2. Hallazgos por nodo\n### Nodo A\n- H-01 (Medio): revisar app\n- H-02 (Medio): No es crítico, pero vigilar disco\n## 3. Auditoría\n- Evento normal\n"
	if got := countFindings(sectionReport); got != 2 {
		t.Fatalf("expected only findings section items, got %d", got)
	}
	if got := countCriticalFindings(sectionReport); got != 0 {
		t.Fatalf("expected negated crítico not to count, got %d", got)
	}
	noFindingSection := "## Resumen\n- Dato uno\n## Riesgos\n- Dato dos\n"
	if got := countFindings(noFindingSection); got != 0 {
		t.Fatalf("expected 0 findings when no findings section/markers exist, got %d", got)
	}
}

func TestRunDueClaimsAndCompletesScheduledRun(t *testing.T) {
	store := db.NewMemoryStore()
	now := time.Date(2026, 12, 23, 17, 30, 0, 0, time.UTC)
	due := now.Add(-time.Minute)
	auto := db.Automation{
		ID: "auto_test", Name: "Diaria", Prompt: "Audita", Schedule: "30 12 * * *",
		Timezone: "America/Lima", Enabled: true, NotifyPush: false, NextRunAt: &due,
	}
	if err := store.CreateAutomation(context.Background(), auto); err != nil {
		t.Fatal(err)
	}
	svc := NewService(store, stubAssistant{}, nil, nil, SMTPConfig{})
	svc.Now = func() time.Time { return now }
	if err := svc.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	stored, _, _ := store.GetAutomation(context.Background(), auto.ID)
	if stored.LastStatus != "completed" || stored.LastRunAt == nil || stored.NextRunAt == nil || !stored.NextRunAt.After(now) {
		t.Fatalf("unexpected automation state after due run: %+v", stored)
	}
	runs, _ := store.ListAutomationRuns(context.Background(), auto.ID, 10)
	if len(runs) != 1 || runs[0].Status != "completed" || runs[0].Report == "" || runs[0].CriticalFindings == 0 {
		t.Fatalf("unexpected scheduled run: %+v", runs)
	}
	// A second tick before the next run must not execute again.
	if err := svc.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	runs, _ = store.ListAutomationRuns(context.Background(), auto.ID, 10)
	if len(runs) != 1 {
		t.Fatalf("expected no duplicate scheduled run, got %d", len(runs))
	}
}
