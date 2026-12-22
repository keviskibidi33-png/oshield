package engine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestApplyProviderHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://opencode.ai/inference/go/openai/v1/chat/completions", nil)
	applyProviderHeaders(req, "https://opencode.ai/inference/go/openai/v1", "chat_abc123")
	if req.Header.Get("User-Agent") != defaultProviderUserAgent {
		t.Fatalf("unexpected user-agent: %q", req.Header.Get("User-Agent"))
	}
	if got := req.Header.Get("x-opencode-session"); got != "ses_chat_abc123" {
		t.Fatalf("unexpected session header: %q", got)
	}

	req2 := httptest.NewRequest(http.MethodPost, "https://opencode.ai/inference/go/openai/v1/chat/completions", nil)
	applyProviderHeaders(req2, "https://opencode.ai/inference/go/openai/v1", "ses_existing")
	if got := req2.Header.Get("x-opencode-session"); got != "ses_existing" {
		t.Fatalf("expected existing session prefix preserved, got %q", got)
	}

	req3 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/chat/completions", nil)
	applyProviderHeaders(req3, "http://127.0.0.1/v1", "chat_abc")
	if req3.Header.Get("x-opencode-session") != "" {
		t.Fatalf("non-OpenCode endpoint must not receive OpenCode session header")
	}
	if req3.Header.Get("User-Agent") != defaultProviderUserAgent {
		t.Fatalf("expected user-agent on every provider request")
	}
}

func TestFilterProviderModels(t *testing.T) {
	raw := `{"data":[
		{"id":"big-pickle","type":"chat","cost":{"text":{"input":{"price":0},"output":{"price":0}}}},
		{"id":"deepseek-v4.1-flash-free","type":"chat","cost":{"text":{"input":{"price":0},"output":{"price":0}}}},
		{"id":"deepseek-v4-pro","type":"chat","cost":{"text":{"input":{"price":1.74},"output":{"price":3.48}}}},
		{"id":"text-embedding-3-small","type":"embedding"},
		{"id":"gpt-4o-mini"}
	]}`
	var parsed struct {
		Data []providerModelEntry `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatal(err)
	}
	payg := filterProviderModels("https://opencode.ai/inference/openai/v1", parsed.Data)
	if len(payg) != 2 || payg[0] != "deepseek-v4-pro" || payg[1] != "gpt-4o-mini" {
		t.Fatalf("expected free/non-chat models filtered on Console gateway, got %v", payg)
	}
	goModels := filterProviderModels("https://opencode.ai/inference/go/openai/v1", parsed.Data)
	if len(goModels) != 4 || goModels[0] != "big-pickle" || goModels[1] != "deepseek-v4.1-flash-free" {
		t.Fatalf("expected Go gateway to keep chat entries, got %v", goModels)
	}
}

func TestProviderHTTPErrorParsesAndSanitizes(t *testing.T) {
	secretKey := "oc_sk_super_secret_key"
	body := `{"error":{"type":"invalid_request_error","message":"This model is billed from balance. Balance is empty for oc_sk_super_secret_key at https://opencode.ai/console/wrk_01ABCXYZ/billing?credits=1"}}`
	resp := &http.Response{
		StatusCode: http.StatusPaymentRequired,
		Header:     http.Header{"Retry-After": []string{"60"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
	err := providerHTTPError(resp, secretKey)
	if err == nil {
		t.Fatal("expected provider error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "HTTP 402") || !strings.Contains(msg, "Balance is empty") || !strings.Contains(msg, "retry-after: 60") {
		t.Fatalf("unexpected sanitized message: %q", msg)
	}
	if strings.Contains(msg, secretKey) || strings.Contains(msg, "wrk_01ABCXYZ") {
		t.Fatalf("provider error leaked secret or workspace id: %q", msg)
	}
}

func TestProviderHTTPErrorFreeUsageLimit(t *testing.T) {
	body := `{"type":"error","error":{"type":"FreeUsageLimitError","message":"Free usage limit reached. Free models work in OpenCode."}}`
	resp := &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
	err := providerHTTPError(resp, "")
	if err == nil || !strings.Contains(err.Error(), "FreeUsageLimitError") || !strings.Contains(err.Error(), "Free models work in OpenCode") {
		t.Fatalf("expected parsed free limit error, got %v", err)
	}
}

func TestTestOpenAICompatConnectionPerformsChatProbe(t *testing.T) {
	chatCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
				{"id": "big-pickle", "type": "chat", "cost": map[string]any{"text": map[string]any{"input": map[string]any{"price": 0}, "output": map[string]any{"price": 0}}}},
				{"id": "paid-model", "type": "chat", "cost": map[string]any{"text": map[string]any{"input": map[string]any{"price": 1}, "output": map[string]any{"price": 1}}}},
			}})
			return
		}
		if r.URL.Path == "/chat/completions" {
			chatCalls++
			var req struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Model == "bad-model" {
				w.WriteHeader(http.StatusPaymentRequired)
				_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"Balance is empty"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "pong"}}}})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	models, used, _, err := TestOpenAICompatConnection(context.Background(), srv.URL, "sk-test-key", "paid-model")
	if err != nil {
		t.Fatalf("connection test failed: %v", err)
	}
	if chatCalls != 1 || len(models) != 2 || used != "paid-model" {
		t.Fatalf("expected real chat probe, got calls=%d models=%v used=%q", chatCalls, models, used)
	}

	if _, _, _, err := TestOpenAICompatConnection(context.Background(), srv.URL, "sk-test-key", "bad-model"); err == nil || !strings.Contains(err.Error(), "Balance is empty") {
		t.Fatalf("expected provider 402 error from chat probe, got %v", err)
	}
}
