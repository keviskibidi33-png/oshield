package logsig

import (
	"strings"
	"testing"
)

func TestActionableFiltersKnownHostNoiseAndKeepsErrors(t *testing.T) {
	noise := []string{
		`2026-12-26T16:31:17+00:00 ubuntu-geofal qemu-ga: info: guest-exec called: "bash -lc echo error"`,
		`2026-12-26T14:33:17+00:00 ubuntu-geofal dockerd[1067]: time="x" level=error msg="[resolver] failed to query external DNS server" error="read udp: i/o timeout"`,
		`2026-12-26T14:27:40+00:00 ubuntu-geofal dockerd[1067]: 2026/12/26 http2: server: error reading preface from client @: read: connection reset by peer`,
		`2026-12-26T14:28:15+00:00 ubuntu-geofal dockerd[1067]: time="x" level=error msg=/moby.buildkit.v1.Control/Solve error="DeadlineExceeded"`,
		`2026-12-26T14:28:15+00:00 ubuntu-geofal ozyagent[1070]: {"time":"x","level":"WARN","msg":"failed to report telemetry","error":"server returned non-OK status: 500 Internal Server Error"}`,
		`2026-12-25T06:22:54+00:00 ubuntu-geofal dockerd[992]: time="x" level=error msg="Failed to get event" error="error reading from server: EOF"`,
		`2026-12-23T04:16:22+00:00 ubuntu-geofal dockerd[989]: time="x" level=error msg="copy stream failed" error="reading from a closed fifo"`,
	}
	for _, line := range noise {
		if Actionable(line) {
			t.Fatalf("expected noise line to be ignored: %s", line)
		}
	}

	actionable := []string{
		`[CRITICAL] postgresql database query failed: lock timeout after 10000ms`,
		`2026-12-26T14:33:17Z host nginx[10]: [error] upstream timed out`,
		`2026-12-26T14:33:17Z host app[10]: {"level":"ERROR","msg":"database connection refused"}`,
		`kernel: Out of memory: Killed process 1234 (java)`,
		`systemd[1]: Failed to start nginx.service: fatal error`,
	}
	for _, line := range actionable {
		if !Actionable(line) {
			t.Fatalf("expected actionable error: %s", line)
		}
	}
}

func TestSignatureGroupsEquivalentEvents(t *testing.T) {
	oomA := Signature("system", `kernel: Out of memory: Killed process 100 (java)`)
	oomB := Signature("system", `kernel: Out of memory: Killed process 999 (java)`)
	if oomA != "system_oom" || oomA != oomB {
		t.Fatalf("expected stable OOM signature, got %q and %q", oomA, oomB)
	}

	lineA := `2026-12-26T14:20:11Z host dockerd[1067]: failed to connect to registry-1.docker.io after 30s from 192.168.18.10`
	lineB := `2026-12-27T09:01:02Z host dockerd[2222]: failed to connect to registry-1.docker.io after 45s from 10.0.0.9`
	sigA := Signature("docker", lineA)
	sigB := Signature("docker", lineB)
	if sigA != sigB || !strings.HasPrefix(sigA, "docker_") {
		t.Fatalf("expected normalized stable signature, got %q and %q", sigA, sigB)
	}
	if sigA == Signature("nginx", lineA) {
		t.Fatalf("expected service to affect signature, got %q", sigA)
	}
}
