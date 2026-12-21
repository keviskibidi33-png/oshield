package collect

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/filter"
)

const maxContextLines = 200

// CommandRunner abstracts read-only log collection commands for tests.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Collector gathers sanitized diagnostic context logs for detected anomalies.
type Collector struct {
	dockerProxyURL string
	httpClient     *http.Client
	runner         CommandRunner
}

// NewCollector creates a Collector targeting the read-only Docker proxy and journalctl.
func NewCollector(dockerProxyURL string) *Collector {
	return &Collector{
		dockerProxyURL: strings.TrimRight(dockerProxyURL, "/"),
		httpClient:     &http.Client{Timeout: 5 * time.Second},
		runner: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
}

// DockerLogs fetches up to 200 recent stdout/stderr lines from docker-socket-proxy and sanitizes PII/secrets.
func (c *Collector) DockerLogs(ctx context.Context, container string) string {
	if c.dockerProxyURL == "" || container == "" {
		return ""
	}
	url := c.dockerProxyURL + "/containers/" + container + "/logs?stdout=1&stderr=1&tail=200"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := c.httpClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return ""
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return ""
	}
	text := stripDockerStreamHeaders(raw)
	return filter.Sanitize(tailLines(text, maxContextLines))
}

// JournalLogs fetches up to 200 recent lines for a systemd unit and sanitizes PII/secrets.
func (c *Collector) JournalLogs(ctx context.Context, unit string) string {
	if unit == "" {
		return ""
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := c.runner(cmdCtx, "journalctl", "-u", unit, "-n", "200", "--no-pager")
	if err != nil && len(out) == 0 {
		return ""
	}
	return filter.Sanitize(tailLines(string(out), maxContextLines))
}

// stripDockerStreamHeaders removes 8-byte Docker multiplexed stream framing if present.
func stripDockerStreamHeaders(raw []byte) string {
	if len(raw) < 8 || (raw[0] != 1 && raw[0] != 2) || raw[1] != 0 || raw[2] != 0 || raw[3] != 0 {
		return string(raw)
	}
	var buf bytes.Buffer
	i := 0
	for i+8 <= len(raw) {
		if (raw[i] == 1 || raw[i] == 2) && raw[i+1] == 0 && raw[i+2] == 0 && raw[i+3] == 0 {
			frameLen := int(binary.BigEndian.Uint32(raw[i+4 : i+8]))
			i += 8
			if i+frameLen > len(raw) {
				buf.Write(raw[i:])
				break
			}
			buf.Write(raw[i : i+frameLen])
			i += frameLen
		} else {
			buf.Write(raw[i:])
			break
		}
	}
	return buf.String()
}

func tailLines(s string, max int) string {
	lines := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	if len(lines) <= max {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[len(lines)-max:], "\n")
}
