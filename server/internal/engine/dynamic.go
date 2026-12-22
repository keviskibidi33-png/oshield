package engine

import (
	"context"
	"strings"
	"sync"
)

// DynamicStatus describes the active AI engine configuration without exposing secrets.
type DynamicStatus struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	Model    string `json:"model"`
	Active   bool   `json:"active"`
}

// DynamicDiagnoser is a thread-safe Diagnoser wrapper that supports hot-reloading
// between HeuristicDiagnoser and OpenAICompatDiagnoser at runtime.
type DynamicDiagnoser struct {
	mu       sync.RWMutex
	provider string
	baseURL  string
	model    string
	inner    Diagnoser
}

// NewDynamicDiagnoser initializes a DynamicDiagnoser from the default environment configuration.
func NewDynamicDiagnoser() *DynamicDiagnoser {
	d := NewDefaultDiagnoser()
	if oai, ok := d.(*OpenAICompatDiagnoser); ok {
		return &DynamicDiagnoser{
			provider: "openai_compat",
			baseURL:  oai.baseURL,
			model:    oai.model,
			inner:    oai,
		}
	}
	return &DynamicDiagnoser{
		provider: "heuristic",
		inner:    d,
	}
}

// Diagnose delegates to the currently active Diagnoser under a read lock.
func (d *DynamicDiagnoser) Diagnose(ctx context.Context, in IncidentContext) (Diagnosis, error) {
	d.mu.RLock()
	inner := d.inner
	d.mu.RUnlock()
	return inner.Diagnose(ctx, in)
}

// ListModels returns available models if the active diagnoser supports it, or an empty slice.
func (d *DynamicDiagnoser) ListModels(ctx context.Context) ([]string, error) {
	d.mu.RLock()
	inner := d.inner
	d.mu.RUnlock()
	if oai, ok := inner.(*OpenAICompatDiagnoser); ok {
		return oai.ListModels(ctx)
	}
	return nil, nil
}

// Reload hot-swaps the active Diagnoser configuration.
func (d *DynamicDiagnoser) Reload(provider, baseURL, apiKey, model string) {
	p := strings.ToLower(strings.TrimSpace(provider))
	d.mu.Lock()
	defer d.mu.Unlock()

	if p == "" || p == "heuristic" || strings.TrimSpace(apiKey) == "" || strings.TrimSpace(baseURL) == "" {
		d.provider = "heuristic"
		d.baseURL = ""
		d.model = ""
		d.inner = HeuristicDiagnoser{}
		return
	}

	d.provider = "openai_compat"
	d.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	d.model = strings.TrimSpace(model)
	d.inner = NewOpenAICompatDiagnoser(d.baseURL, apiKey, d.model)
}

// Chat delegates to the currently active Assistant implementation, falling back to heuristics.
func (d *DynamicDiagnoser) Chat(ctx context.Context, req ChatRequest) (ChatReply, error) {
	d.mu.RLock()
	inner := d.inner
	d.mu.RUnlock()
	if a, ok := inner.(Assistant); ok && a != nil {
		return a.Chat(ctx, req)
	}
	return HeuristicAssistant{}.Chat(ctx, req)
}

// Status returns a snapshot of the active AI engine configuration.
func (d *DynamicDiagnoser) Status() DynamicStatus {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return DynamicStatus{
		Provider: d.provider,
		BaseURL:  d.baseURL,
		Model:    d.model,
		Active:   d.provider == "openai_compat",
	}
}
