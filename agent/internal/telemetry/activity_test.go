package telemetry

import (
	"strings"
	"testing"
	"time"
)

func TestParseActivityLinesMapsUsersAndCommands(t *testing.T) {
	now := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	lines := []string{
		`2026-12-24T17:30:00+0000 host sudo[100]: alice : TTY=pts/0 ; PWD=/home/alice ; USER=root ; COMMAND=/usr/bin/apt update`,
		`2026-12-24T17:31:00+0000 host sudo[101]: bob : 3 incorrect password attempts ; TTY=pts/1 ; PWD=/home/bob ; USER=root ; COMMAND=/bin/rm -rf /tmp/x`,
		`2026-12-24T17:32:00+0000 host su[102]: pam_unix(su:session): session opened for user root(uid=0) by alice(uid=1000)`,
		`2026-12-24T17:33:00+0000 host sshd[103]: Accepted publickey for alice from 192.168.18.20 port 52322 ssh2`,
		`2026-12-24T17:34:00+0000 host sshd[104]: Failed password for invalid user eve from 10.0.0.9 port 4444 ssh2`,
		`2026-12-24T17:35:00+0000 host sudo[105]: alice : TTY=pts/0 ; PWD=/tmp ; USER=root ; COMMAND=/usr/bin/curl -H "Authorization: Bearer secret-token-value" https://example.test`,
		`2026-12-24 17:36:00 unimportant line without known daemon`,
	}
	events := parseActivityLines(lines, now)
	if len(events) != 6 {
		t.Fatalf("expected 6 parsed events, got %d: %+v", len(events), events)
	}
	byKind := map[string]ActivityEvent{}
	for _, ev := range events {
		byKind[ev.Kind+"/"+ev.User] = ev
	}
	cmd := byKind["command/alice"]
	if cmd.TargetUser != "root" || cmd.Result != "ok" || cmd.TTY != "pts/0" || cmd.Workdir != "/home/alice" || !strings.Contains(cmd.Command, "/usr/bin/apt update") {
		t.Fatalf("unexpected sudo command event: %+v", cmd)
	}
	if denied := byKind["command/bob"]; denied.Result != "denied" || denied.TargetUser != "root" {
		t.Fatalf("expected denied sudo event for bob, got %+v", denied)
	}
	if session := byKind["session/alice"]; session.TargetUser != "root" || session.Result != "ok" {
		t.Fatalf("unexpected su session event: %+v", session)
	}
	if auth := byKind["auth/alice"]; auth.Result != "ok" || !strings.Contains(auth.Command, "SSH login") {
		t.Fatalf("unexpected ssh accepted event: %+v", auth)
	}
	if failed := byKind["auth/eve"]; failed.Result != "failed" {
		t.Fatalf("unexpected ssh failed event: %+v", failed)
	}
	secret := byKind["command/alice"]
	foundRedacted := false
	for _, ev := range events {
		if strings.Contains(ev.Command, "secret-token-value") {
			t.Fatalf("bearer token was leaked in command: %+v", ev)
		}
		if strings.Contains(ev.Command, "curl") && strings.Contains(ev.Command, "Bearer [REDACTED_TOKEN]") {
			foundRedacted = true
		}
	}
	if !foundRedacted {
		t.Fatalf("expected bearer token redaction, got events %+v (first=%+v)", events, secret)
	}
	if !events[0].OccurredAt.After(events[len(events)-1].OccurredAt) {
		t.Fatalf("expected newest events first: %+v", events)
	}
}

func TestParseActivityClassicAuthLogTimestamps(t *testing.T) {
	now := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	events := parseActivityLines([]string{
		`Dec 24 16:38:55 pve sudo[999]: root : TTY=pts/0 ; PWD=/root ; USER=root ; COMMAND=/usr/bin/qm list`,
	}, now)
	if len(events) != 1 || events[0].User != "root" || !strings.Contains(events[0].Command, "qm list") {
		t.Fatalf("unexpected classic auth log event: %+v", events)
	}
}
