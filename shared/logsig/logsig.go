// Package logsig classifies host log lines and derives stable incident signatures.
package logsig

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var (
	structuredLevelRe = regexp.MustCompile(`(?i)(?:^|[\s{,])\s*"?(?:level|lvl|severity)"?\s*[:=]\s*"?([a-z]+)`)
	upperSeverityRe   = regexp.MustCompile(`\b(?:EMERG|ALERT|CRITICAL|CRIT|FATAL|PANIC|ERROR)\b`)
	uuidRe            = regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	ipv4Re            = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	domainRe          = regexp.MustCompile(`\b[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+\b`)
	hexRunRe          = regexp.MustCompile(`\b[0-9a-f]{8,}\b`)
	numberRe          = regexp.MustCompile(`\d+`)
)

var noiseSubstrings = []string{
	"guest-exec called",
	"qemu-ga: info:",
	"ozyagent[",
	"level=debug",
	"level=info",
	"level=warning",
	"level=warn",
	"http2: server: error reading preface from client",
	"[resolver] failed to query external dns server",
	"failed to get event\" error=\"error reading from server: eof",
	"failed to get event error=\"error reading from server: eof",
	"failed to resolve source metadata",
	"moby.buildkit",
	"copy stream failed",
	"reading from a closed fifo",
	"healthcheck failed",
	"failed check for fsverity support",
}

// Actionable reports whether a log line represents a real failure signal rather
// than known benign daemon noise or self-monitoring chatter.
func Actionable(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}
	lower := strings.ToLower(line)
	for _, fragment := range noiseSubstrings {
		if strings.Contains(lower, fragment) {
			return false
		}
	}
	if level := structuredLevel(lower); level != "" {
		return isErrorLevel(level)
	}
	if upperSeverityRe.MatchString(line) {
		return true
	}
	for _, marker := range []string{
		"[error]", " error: ", "error: ", "killed process", "oom-killer", "oomkilled",
		"out of memory", "no space left on device", "segmentation fault", "segfault",
		"deadlock detected", "lock timeout", "fatal:", "panic:", "fatal error", "critical error",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// Signature derives a stable grouping signature for an actionable log line.
func Signature(service, line string) string {
	service = normalizeService(service)
	lower := strings.ToLower(strings.TrimSpace(line))
	switch {
	case strings.Contains(lower, "out of memory"), strings.Contains(lower, "oom-killer"),
		strings.Contains(lower, "oomkilled"), strings.Contains(lower, "killed process"):
		return service + "_oom"
	case strings.Contains(lower, "no space left on device"), strings.Contains(lower, "disk quota exceeded"):
		return service + "_disk_full"
	case strings.Contains(lower, "deadlock detected"):
		return service + "_postgres_deadlock"
	case strings.Contains(lower, "lock timeout"):
		return service + "_postgres_lock_timeout"
	case strings.Contains(lower, "connection refused"):
		return service + "_connection_refused"
	case strings.Contains(lower, "segfault"), strings.Contains(lower, "segmentation fault"):
		return service + "_segfault"
	}
	normalized := uuidRe.ReplaceAllString(lower, "<uuid>")
	normalized = ipv4Re.ReplaceAllString(normalized, "<ip>")
	normalized = domainRe.ReplaceAllString(normalized, "<host>")
	normalized = hexRunRe.ReplaceAllString(normalized, "<hex>")
	normalized = numberRe.ReplaceAllString(normalized, "<n>")
	normalized = strings.Join(strings.Fields(normalized), " ")
	if len(normalized) > 240 {
		normalized = normalized[:240]
	}
	sum := sha256.Sum256([]byte(service + "|" + normalized))
	return service + "_" + hex.EncodeToString(sum[:6])
}

func structuredLevel(lower string) string {
	m := structuredLevelRe.FindStringSubmatch(lower)
	if len(m) != 2 {
		return ""
	}
	return m[1]
}

func isErrorLevel(level string) bool {
	switch level {
	case "error", "err", "critical", "crit", "fatal", "panic", "emerg", "alert":
		return true
	default:
		return false
	}
}

func normalizeService(service string) string {
	service = strings.ToLower(strings.TrimSpace(service))
	if service == "" {
		return "system"
	}
	var b strings.Builder
	for _, r := range service {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "_-")
	if out == "" {
		return "system"
	}
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}
