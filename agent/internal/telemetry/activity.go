package telemetry

import (
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/filter"
)

const (
	activityCacheTTL = 60 * time.Second
	maxActivityItems = 80
)

var (
	journalLineRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2}))\s+\S+\s+(.*)$`)
	classicLineRe = regexp.MustCompile(`^([A-Z][a-z]{2})\s+(\d{1,2})\s+(\d{2}:\d{2}:\d{2})\s+\S+\s+(.*)$`)
	sudoPayloadRe = regexp.MustCompile(`sudo(?:\[\d+\])?:\s+(.+)$`)
	suPayloadRe   = regexp.MustCompile(`\bsu(?:\[\d+\])?:\s+(.+)$`)
	sshPayloadRe  = regexp.MustCompile(`sshd(?:-session)?(?:\[\d+\])?:\s+(.+)$`)
	sudoUserRe    = regexp.MustCompile(`^\s*([^\s:]+)\s+:\s+(.*)$`)
	sessionOpenRe = regexp.MustCompile(`session opened for user ([^(]+?)\(uid=\d+\) by ([^(]+?)\(uid=\d+\)`)
	sudoUserKVRe  = regexp.MustCompile(`USER=([^\s;]+)`)
	sudoTTYRe     = regexp.MustCompile(`TTY=([^\s;]+)`)
	sudoPwdRe     = regexp.MustCompile(`PWD=([^\s;]+)`)
	sshAcceptRe   = regexp.MustCompile(`Accepted\s+(\S+)\s+for\s+(\S+)\s+from\s+(\S+)`)
	sshFailedRe   = regexp.MustCompile(`Failed\s+(\S+)\s+for\s+(?:invalid user\s+)?(\S+)\s+from\s+(\S+)`)
)

func (c *Collector) collectActivity() *ActivityStatus {
	c.activityMu.Lock()
	defer c.activityMu.Unlock()
	now := time.Now().UTC()
	if c.activityCache != nil && now.Sub(c.activityAt) < activityCacheTTL {
		return c.activityCache
	}
	status := collectActivityNow(c.activitySince, now)
	c.activityCache = status
	c.activityAt = now
	return status
}

func collectActivityNow(since string, now time.Time) *ActivityStatus {
	if since == "" {
		since = "7 days ago"
	}
	status := &ActivityStatus{Since: since, CollectedAt: now}
	var lines []string
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	out, err := exec.CommandContext(ctx, "journalctl", "--no-pager", "-o", "short-iso", "--since", since, "-n", "1200",
		"-t", "sudo", "-t", "su", "-t", "sshd", "-t", "sshd-session").Output()
	cancel()
	if err == nil && len(out) > 0 {
		status.Source = "journalctl"
		lines = strings.Split(string(out), "\n")
	}
	if len(lines) == 0 {
		for _, path := range []string{"/var/log/auth.log", "/var/log/secure"} {
			raw, err := readTail(path, 512*1024)
			if err != nil || len(raw) == 0 {
				continue
			}
			status.Source = path
			lines = strings.Split(string(raw), "\n")
			break
		}
	}
	if len(lines) == 0 {
		status.Source = "unavailable"
		return status
	}
	status.Events = parseActivityLines(lines, now)
	return status
}

func readTail(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	offset := int64(0)
	if info.Size() > maxBytes {
		offset = info.Size() - maxBytes
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

func parseActivityLines(lines []string, now time.Time) []ActivityEvent {
	seen := make(map[string]struct{})
	var events []ActivityEvent
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		ts, body, ok := parseActivityTimestamp(line, now)
		if !ok {
			continue
		}
		event, ok := parseActivityBody(strings.TrimSpace(body), ts)
		if !ok {
			continue
		}
		key := event.OccurredAt.UTC().Format(time.RFC3339Nano) + "|" + event.User + "|" + event.TargetUser + "|" + event.Kind + "|" + event.Result + "|" + event.Command
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool { return events[i].OccurredAt.After(events[j].OccurredAt) })
	if len(events) > maxActivityItems {
		events = events[:maxActivityItems]
	}
	return events
}

func parseActivityTimestamp(line string, now time.Time) (time.Time, string, bool) {
	if m := journalLineRe.FindStringSubmatch(line); len(m) == 3 {
		raw := normalizeZone(m[1])
		if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return ts.UTC(), m[2], true
		}
	}
	if m := classicLineRe.FindStringSubmatch(line); len(m) == 5 {
		raw := m[1] + " " + m[2] + " " + m[3] + " " + now.In(time.Local).Format("2006")
		if ts, err := time.ParseInLocation("Jan 2 15:04:05 2006", raw, time.Local); err == nil {
			if ts.After(now.Add(24 * time.Hour)) {
				ts = ts.AddDate(-1, 0, 0)
			}
			return ts.UTC(), m[4], true
		}
	}
	return time.Time{}, "", false
}

func normalizeZone(ts string) string {
	if len(ts) >= 5 {
		tail := ts[len(ts)-5:]
		if (tail[0] == '+' || tail[0] == '-') && tail[3] != ':' {
			return ts[:len(ts)-2] + ":" + ts[len(ts)-2:]
		}
	}
	return ts
}

func parseActivityBody(body string, ts time.Time) (ActivityEvent, bool) {
	event := ActivityEvent{OccurredAt: ts}
	if m := sudoPayloadRe.FindStringSubmatch(body); len(m) == 2 {
		payload := strings.TrimSpace(m[1])
		event.Source = "sudo"
		if sm := sessionOpenRe.FindStringSubmatch(payload); len(sm) == 3 {
			event.Kind = "session"
			event.User = cleanIdentity(sm[2])
			event.TargetUser = cleanIdentity(sm[1])
			event.Command = "sudo session opened"
			event.Result = "ok"
			return event, true
		}
		if um := sudoUserRe.FindStringSubmatch(payload); len(um) == 3 {
			event.User = cleanIdentity(um[1])
			detail := um[2]
			lower := strings.ToLower(detail)
			denied := strings.Contains(lower, "incorrect password") || strings.Contains(lower, "not in sudoers") ||
				strings.Contains(lower, "command not allowed") || strings.Contains(lower, "authentication failure") ||
				strings.Contains(lower, "not allowed")
			if idx := strings.Index(detail, "COMMAND="); idx >= 0 {
				event.Kind = "command"
				event.Command = cleanCommand(detail[idx+len("COMMAND="):])
				if event.Command == "" {
					return ActivityEvent{}, false
				}
			} else {
				event.Kind = "privilege_denied"
				event.Command = cleanCommand(detail)
			}
			if mk := sudoUserKVRe.FindStringSubmatch(detail); len(mk) == 2 {
				event.TargetUser = cleanIdentity(mk[1])
			}
			if mk := sudoTTYRe.FindStringSubmatch(detail); len(mk) == 2 {
				event.TTY = cleanIdentity(mk[1])
			}
			if mk := sudoPwdRe.FindStringSubmatch(detail); len(mk) == 2 {
				event.Workdir = sanitizePathOrValue(mk[1], 128)
			}
			if denied {
				event.Result = "denied"
			} else {
				event.Result = "ok"
			}
			return event, event.Command != ""
		}
		return ActivityEvent{}, false
	}
	if m := suPayloadRe.FindStringSubmatch(body); len(m) == 2 {
		payload := strings.TrimSpace(m[1])
		event.Source = "su"
		if sm := sessionOpenRe.FindStringSubmatch(payload); len(sm) == 3 {
			event.Kind = "session"
			event.User = cleanIdentity(sm[2])
			event.TargetUser = cleanIdentity(sm[1])
			event.Command = "su session opened"
			event.Result = "ok"
			return event, true
		}
		return ActivityEvent{}, false
	}
	if m := sshPayloadRe.FindStringSubmatch(body); len(m) == 2 {
		payload := strings.TrimSpace(m[1])
		event.Source = "sshd"
		if sm := sshAcceptRe.FindStringSubmatch(payload); len(sm) == 4 {
			event.Kind = "auth"
			event.User = cleanIdentity(sm[2])
			event.Result = "ok"
			event.Command = "SSH login (" + cleanIdentity(sm[1]) + ") from " + cleanIdentity(sm[3])
			return event, true
		}
		if sm := sshFailedRe.FindStringSubmatch(payload); len(sm) == 4 {
			event.Kind = "auth"
			event.User = cleanIdentity(sm[2])
			event.Result = "failed"
			event.Command = "SSH failed login (" + cleanIdentity(sm[1]) + ") from " + cleanIdentity(sm[3])
			return event, true
		}
	}
	return ActivityEvent{}, false
}

func cleanIdentity(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

func sanitizePathOrValue(s string, max int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s))
	if len(s) > max {
		s = s[:max]
	}
	return s
}

func cleanCommand(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	command = filter.Sanitize(command)
	command = strings.Join(strings.Fields(command), " ")
	if len(command) > maxCommandBytes {
		command = strings.TrimSpace(command[:maxCommandBytes])
	}
	return command
}

const maxCommandBytes = 400
