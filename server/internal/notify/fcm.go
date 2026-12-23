package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const fcmScope = "https://www.googleapis.com/auth/firebase.messaging"

// Notifier dispatches minimal push notifications (never including sensitive log content).
type Notifier interface {
	SendEvent(ctx context.Context, fcmTokens []string, eventType, targetID string) error
}

// NoopNotifier is used when FCM credentials are not configured.
type NoopNotifier struct{}

// SendEvent is a no-op.
func (NoopNotifier) SendEvent(_ context.Context, _ []string, _, _ string) error {
	return nil
}

// FCMNotifier sends data-only messages via Firebase Cloud Messaging HTTP v1.
type FCMNotifier struct {
	projectID   string
	endpoint    string
	tokenSource oauth2.TokenSource
	httpClient  *http.Client
}

// NewDefaultNotifier initializes an FCMNotifier from FCM_SERVICE_ACCOUNT_JSON or FCM_SERVICE_ACCOUNT_FILE,
// returning a NoopNotifier if neither is set.
func NewDefaultNotifier() Notifier {
	var raw []byte
	if inline := strings.TrimSpace(os.Getenv("FCM_SERVICE_ACCOUNT_JSON")); inline != "" {
		raw = []byte(inline)
	} else if filePath := strings.TrimSpace(os.Getenv("FCM_SERVICE_ACCOUNT_FILE")); filePath != "" {
		b, err := os.ReadFile(filePath)
		if err != nil {
			slog.Warn("failed to read FCM_SERVICE_ACCOUNT_FILE; push disabled", "error", err)
			return NoopNotifier{}
		}
		raw = b
	}
	if len(raw) == 0 {
		return NoopNotifier{}
	}

	var meta struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil || meta.ProjectID == "" {
		slog.Warn("invalid FCM service account json; push disabled")
		return NoopNotifier{}
	}

	creds, err := google.CredentialsFromJSONWithType(context.Background(), raw, google.ServiceAccount, fcmScope)
	if err != nil {
		slog.Warn("failed to load FCM oauth2 credentials; push disabled", "error", err)
		return NoopNotifier{}
	}

	return &FCMNotifier{
		projectID:   meta.ProjectID,
		endpoint:    fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", meta.ProjectID),
		tokenSource: creds.TokenSource,
		httpClient:  &http.Client{Timeout: 8 * time.Second},
	}
}

// SendEvent sends a minimal {type, id} FCM notification to all registered tokens.
func (f *FCMNotifier) SendEvent(ctx context.Context, fcmTokens []string, eventType, targetID string) error {
	if len(fcmTokens) == 0 {
		return nil
	}
	tok, err := f.tokenSource.Token()
	if err != nil {
		return fmt.Errorf("fcm oauth2 token: %w", err)
	}

	var lastErr error
	for _, devTok := range fcmTokens {
		if devTok == "" {
			continue
		}
		payload := map[string]interface{}{
			"message": map[string]interface{}{
				"token": devTok,
				"data": map[string]string{
					"type": eventType,
					"id":   targetID,
				},
				"notification": map[string]string{
					"title": "OzyShield",
					"body":  pushBody(eventType),
				},
				"android": map[string]interface{}{
					"priority": "high",
				},
			},
		}
		body, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.endpoint, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)

		resp, err := f.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("fcm returned HTTP %d", resp.StatusCode)
		}
	}
	return lastErr
}

func pushBody(eventType string) string {
	switch eventType {
	case "incident":
		return "Nuevo incidente crítico. Abre OzyShield para revisar."
	case "resolved":
		return "Remediación verificada correctamente."
	case "remediation_failed":
		return "La remediación requiere revisión manual."
	case "vm_down":
		return "Alerta de VM o servicio caído."
	case "automation":
		return "Informe de automatización listo. Abre OzyShield para revisarlo."
	default:
		return "Requiere revisión en OzyShield."
	}
}
