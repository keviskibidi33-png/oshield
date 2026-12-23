package breakglass

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/deadman"
	"github.com/ozyshield/ozyshield-agent/internal/executor"
	"github.com/ozyshield/ozyshield-agent/internal/trust"
	"github.com/ozyshield/ozyshield-shared/envelope"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// Server exposes a minimal Tailscale-only break-glass endpoint on pve (100.86.96.123:8443)
// accepting only signed vm.start / vm.reboot for VM 100 with local TOTP verification.
type Server struct {
	addr           string
	trustedKeysDir string
	totpSecretFile string
	execFn         func(ctx context.Context, signed envelope.SignedEnvelope) (executor.Result, error)
	deadman        *deadman.Switch
	qmStatusFn     func(ctx context.Context) string
	mu             sync.Mutex
	attempts       []time.Time
}

// NewServer creates a break-glass HTTP/TLS handler.
func NewServer(addr, trustedKeysDir, totpSecretFile string, dm *deadman.Switch) *Server {
	s := &Server{
		addr:           addr,
		trustedKeysDir: trustedKeysDir,
		totpSecretFile: totpSecretFile,
		deadman:        dm,
		qmStatusFn: func(ctx context.Context) string {
			out, err := exec.CommandContext(ctx, "sudo", "-n", "qm", "status", "100").CombinedOutput()
			if err != nil {
				return "unknown"
			}
			return strings.TrimSpace(string(out))
		},
		execFn: func(ctx context.Context, signed envelope.SignedEnvelope) (executor.Result, error) {
			in, _ := json.Marshal(signed)
			cmd := exec.CommandContext(ctx, "sudo", "/usr/local/bin/ozy-exec")
			cmd.Stdin = strings.NewReader(string(in))
			out, err := cmd.CombinedOutput()
			var res executor.Result
			_ = json.Unmarshal(out, &res)
			return res, err
		},
	}
	return s
}

// Handler returns the http.Handler for the break-glass API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", s.withCORS(s.handleStatus))
	mux.HandleFunc("POST /action", s.withCORS(s.handleAction))
	return mux
}

func (s *Server) withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "https://localhost" || origin == "capacitor://localhost" || (strings.HasPrefix(origin, "https://") && strings.HasSuffix(origin, ".ts.net")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	var alerts []deadman.AlertRecord
	if s.deadman != nil {
		alerts = s.deadman.RecentAlerts()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"mode":          "contingency_pve",
		"vm_100_status": s.qmStatusFn(r.Context()),
		"recent_alerts": alerts,
		"timestamp":     time.Now().UTC(),
	})
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	if !s.allowRate() {
		http.Error(w, `{"error":"rate limit exceeded"}`, http.StatusTooManyRequests)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var p struct {
		PayloadB64 string `json:"payload_b64"`
		SigB64     string `json:"sig_b64"`
		TOTPCode   string `json:"totp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.PayloadB64 == "" || p.SigB64 == "" {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if !s.verifyLocalTOTP(p.TOTPCode) {
		http.Error(w, `{"error":"invalid TOTP code"}`, http.StatusForbidden)
		return
	}

	keys, err := trust.LoadTrustedKeys(s.trustedKeysDir)
	if err != nil {
		http.Error(w, `{"error":"trusted keys unavailable"}`, http.StatusInternalServerError)
		return
	}
	signed := envelope.SignedEnvelope{PayloadB64: p.PayloadB64, SigB64: p.SigB64}
	env, err := envelope.Verify(signed, "pve", keys, time.Now().UTC())
	if err != nil {
		http.Error(w, `{"error":"signature verification failed"}`, http.StatusForbidden)
		return
	}
	if (env.ActionID != "vm.start" && env.ActionID != "vm.reboot") || env.Params["vmid"] != "100" {
		http.Error(w, `{"error":"only vm.start or vm.reboot on vmid 100 permitted in break-glass"}`, http.StatusForbidden)
		return
	}

	res, execErr := s.execFn(r.Context(), signed)
	if execErr != nil {
		http.Error(w, `{"error":"execution failed"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) verifyLocalTOTP(code string) bool {
	if s.totpSecretFile == "" || code == "" {
		return false
	}
	raw, err := os.ReadFile(s.totpSecretFile)
	if err != nil {
		return false
	}
	secret := strings.TrimSpace(string(raw))
	ok, err := totp.ValidateCustom(code, secret, time.Now().UTC(), totp.ValidateOpts{
		Period: 30, Skew: 1, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && ok
}

func (s *Server) allowRate() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	kept := s.attempts[:0]
	for _, t := range s.attempts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= 5 {
		s.attempts = kept
		return false
	}
	s.attempts = append(kept, now)
	return true
}
