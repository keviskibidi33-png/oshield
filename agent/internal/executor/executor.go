package executor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/filter"
	"github.com/ozyshield/ozyshield-agent/internal/trust"
	"github.com/ozyshield/ozyshield-shared/catalog"
	"github.com/ozyshield/ozyshield-shared/envelope"
)

const maxOutputBytes = 8192

// Runner executes a fixed argv binary without a shell.
type Runner func(ctx context.Context, name string, args ...string) (int, string, error)

// Result is returned by ozy-exec on stdout.
type Result struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	DryRun   bool   `json:"dry_run"`
}

// Executor re-verifies cryptographic signatures and allowlist.yaml before running fixed argv templates.
type Executor struct {
	allowlistPath  string
	trustedKeysDir string
	nonceStorePath string
	runner         Runner
	truncateFn     func(path string) error
	nowFn          func() time.Time
}

// NewExecutor creates an Executor using standard OS command execution (no shell).
func NewExecutor(allowlistPath, trustedKeysDir, nonceStorePath string) *Executor {
	return &Executor{
		allowlistPath:  allowlistPath,
		trustedKeysDir: trustedKeysDir,
		nonceStorePath: nonceStorePath,
		runner:         defaultRunner,
		truncateFn:     func(p string) error { return os.Truncate(p, 0) },
		nowFn:          time.Now,
	}
}

func defaultRunner(ctx context.Context, name string, args ...string) (int, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		exitCode = 1
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		}
	}
	return exitCode, string(out), err
}

// Execute verifies the signed envelope, checks allowlist.yaml, and runs the fixed argv template.
func (e *Executor) Execute(ctx context.Context, signed envelope.SignedEnvelope) (Result, error) {
	al, err := catalog.LoadAllowlistFile(e.allowlistPath)
	if err != nil {
		return Result{ExitCode: 1}, fmt.Errorf("load allowlist: %w", err)
	}
	keys, err := trust.LoadTrustedKeys(e.trustedKeysDir)
	if err != nil {
		return Result{ExitCode: 1}, fmt.Errorf("load trusted keys: %w", err)
	}

	now := e.nowFn().UTC()
	env, err := envelope.Verify(signed, al.NodeID, keys, now)
	if err != nil {
		return Result{ExitCode: 1}, err
	}

	if err := catalog.Validate(env.ActionID, env.Params, al); err != nil {
		return Result{ExitCode: 1}, err
	}

	ns := trust.NewNonceStore(e.nonceStorePath)
	if !ns.Consume(env.Nonce, env.ExpiresAt, now) {
		return Result{ExitCode: 1}, fmt.Errorf("nonce replay rejected")
	}

	cmds, err := e.buildCommands(ctx, env.ActionID, env.Params)
	if err != nil {
		return Result{ExitCode: 1}, err
	}

	selfImpacting := catalog.IsSelfImpacting(env.ActionID, env.Params, al)
	if al.Mode == "dry_run" {
		var desc []string
		for _, c := range cmds {
			desc = append(desc, strings.Join(c, " "))
		}
		return Result{
			ExitCode: 0,
			DryRun:   true,
			Output:   fmt.Sprintf("[dry_run] would execute: %s (self_impacting=%v)", strings.Join(desc, " && "), selfImpacting),
		}, nil
	}

	var outputs []string
	for _, argv := range cmds {
		if argv[0] == "__truncate_docker_log__" {
			if err := e.truncateFn(argv[1]); err != nil {
				return Result{ExitCode: 1, Output: clampAndSanitize(err.Error())}, err
			}
			outputs = append(outputs, "truncated docker log")
			continue
		}
		if selfImpacting {
			unitName := "ozy-action-" + env.ApprovalID
			argv = append([]string{"systemd-run", "--unit=" + unitName, "--on-active=3s"}, argv...)
		}
		cmdCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		code, out, runErr := e.runner(cmdCtx, argv[0], argv[1:]...)
		cancel()
		outputs = append(outputs, out)
		if runErr != nil || code != 0 {
			return Result{ExitCode: code, Output: clampAndSanitize(strings.Join(outputs, "\n"))}, runErr
		}
	}

	return Result{
		ExitCode: 0,
		Output:   clampAndSanitize(strings.Join(outputs, "\n")),
	}, nil
}

func (e *Executor) buildCommands(ctx context.Context, actionID string, params map[string]string) ([][]string, error) {
	switch actionID {
	case "docker.restart":
		return [][]string{{"docker", "restart", "--time", "30", params["container"]}}, nil
	case "docker.start":
		return [][]string{{"docker", "start", params["container"]}}, nil
	case "docker.stop":
		return [][]string{{"docker", "stop", "--time", "30", params["container"]}}, nil
	case "docker.image_prune":
		return [][]string{
			{"docker", "image", "prune", "-f", "--filter", "until=168h"},
			{"docker", "builder", "prune", "-f"},
		}, nil
	case "logs.journal_vacuum":
		return [][]string{{"journalctl", "--vacuum-size=" + params["size"]}}, nil
	case "logs.docker_truncate":
		cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		code, out, err := e.runner(cmdCtx, "docker", "inspect", "--format={{.LogPath}}", params["container"])
		cancel()
		if err != nil || code != 0 {
			return nil, fmt.Errorf("failed to resolve docker log path: %v", err)
		}
		logPath := strings.TrimSpace(out)
		if !strings.HasPrefix(logPath, "/var/lib/docker/containers/") || !strings.HasSuffix(logPath, "-json.log") {
			return nil, fmt.Errorf("unexpected docker log path %q", logPath)
		}
		return [][]string{{"__truncate_docker_log__", logPath}}, nil
	case "systemd.restart":
		return [][]string{{"systemctl", "restart", params["unit"]}}, nil
	case "vm.start":
		return [][]string{{"qm", "start", params["vmid"]}}, nil
	case "vm.reboot":
		return [][]string{{"qm", "reboot", params["vmid"]}}, nil
	default:
		return nil, fmt.Errorf("unsupported action_id %q", actionID)
	}
}

func clampAndSanitize(s string) string {
	if len(s) > maxOutputBytes {
		s = s[:maxOutputBytes] + "\n...[truncated]"
	}
	return filter.Sanitize(strings.TrimSpace(s))
}
