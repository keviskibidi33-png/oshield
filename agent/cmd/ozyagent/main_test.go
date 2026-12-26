package main

import "testing"

func TestIsActionableErrorIgnoresDockerdNoise(t *testing.T) {
	tests := []struct {
		name string
		line string
		want bool
	}{
		{
			name: "dockerd healthcheck warning embeds error field",
			line: `dockerd[1006]: time="2026-12-23T13:22:28Z" level=warning msg="healthcheck failed" error="Unavailable"`,
			want: false,
		},
		{
			name: "fsverity warning",
			line: `dockerd[1006]: time="2026-12-23T12:31:21Z" level=warning msg="failed check for fsverity support" error="enable fsverity failed"`,
			want: false,
		},
		{
			name: "transient docker copy stream noise is ignored",
			line: `dockerd[989]: time="2026-12-23T04:16:22Z" level=error msg="copy stream failed" error="reading from a closed fifo" stream=stderr`,
			want: false,
		},
		{
			name: "docker daemon real error is actionable",
			line: `dockerd[989]: time="2026-12-23T04:16:22Z" level=error msg="failed to start container" error="no space left on device"`,
			want: true,
		},
		{
			name: "qemu guest-exec command text is ignored",
			line: `qemu-ga: info: guest-exec called: "bash -lc grep -Ei error /var/log/syslog"`,
			want: false,
		},
		{
			name: "critical log is actionable",
			line: `[CRITICAL] postgresql database query failed: lock timeout after 10000ms`,
			want: true,
		},
		{
			name: "normal info line is ignored",
			line: `nginx: worker process started successfully`,
			want: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isActionableError(tc.line); got != tc.want {
				t.Fatalf("isActionableError(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}
