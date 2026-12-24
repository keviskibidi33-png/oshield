package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/actions"
	"github.com/ozyshield/ozyshield-agent/internal/breakglass"
	"github.com/ozyshield/ozyshield-agent/internal/client"
	"github.com/ozyshield/ozyshield-agent/internal/collect"
	"github.com/ozyshield/ozyshield-agent/internal/config"
	"github.com/ozyshield/ozyshield-agent/internal/deadman"
	"github.com/ozyshield/ozyshield-agent/internal/discovery"
	"github.com/ozyshield/ozyshield-agent/internal/filter"
	"github.com/ozyshield/ozyshield-agent/internal/heartbeat"
	"github.com/ozyshield/ozyshield-agent/internal/monitor"
	"github.com/ozyshield/ozyshield-agent/internal/telemetry"
	"github.com/ozyshield/ozyshield-agent/internal/trust"
	"github.com/ozyshield/ozyshield-agent/internal/watch"
	"github.com/ozyshield/ozyshield-shared/catalog"
)

func main() {
	if len(os.Args) >= 4 && os.Args[1] == "trust-device" {
		pemBytes, err := os.ReadFile(os.Args[3])
		if err != nil {
			fmt.Fprintf(os.Stderr, "read pubkey: %v\n", err)
			os.Exit(1)
		}
		fp, err := trust.TrustDeviceFile("/etc/ozyshield/trusted_devices.d", os.Args[2], pemBytes)
		if err != nil {
			fmt.Fprintf(os.Stderr, "trust-device: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Trusted device %s (fingerprint: %s)\n", os.Args[2], fp)
		return
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	slog.Info("starting ozyshield agent")

	cfg := config.LoadConfig()
	if cfg.ClientToken == "" {
		slog.Error("OZY_CLIENT_TOKEN is required")
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// 1. System discovery
	sysMap := discovery.ScanSystem(ctx)
	if err := client.ReportDiscovery(ctx, cfg.ServerURL, cfg.ClientToken, cfg.NodeID, sysMap); err != nil {
		slog.Warn("failed to report discovery", "error", err)
	}

	// 2. Heartbeat every 30s (with read-only host telemetry) & action long-poll puller
	hb := heartbeat.NewSender(cfg.ServerURL, cfg.ClientToken, cfg.NodeID, cfg.AgentVersion, cfg.Mode, cfg.AllowlistPath)
	telCollector := telemetry.NewCollector(cfg.DiskPaths)
	telCollector.EnableActivity(cfg.ActivitySince)
	if cfg.Mode == "pve" {
		telCollector.EnablePVE(cfg.PVETokenFile, cfg.PVEAPIURL, cfg.PVECAFile)
	} else {
		telCollector.EnableDocker(cfg.DockerProxyURL)
	}
	hb.SetTelemetryProvider(func() json.RawMessage {
		raw, err := json.Marshal(telCollector.Collect())
		if err != nil {
			return nil
		}
		return raw
	})
	go hb.Run(ctx, heartbeat.DefaultInterval)

	puller := actions.NewPuller(cfg.ServerURL, cfg.ClientToken, cfg.NodeID, "/etc/ozyshield/trusted_devices.d", cfg.DockerProxyURL)
	go puller.Run(ctx)

	// 3. Watchers + context collector
	collector := collect.NewCollector(cfg.DockerProxyURL)
	diskWatcher := watch.NewDiskWatcher(cfg.DiskPaths)
	var dockerWatcher *watch.DockerWatcher
	var pveWatcher *watch.PVEWatcher

	if cfg.Mode == "pve" {
		vmIDs := configuredPVEVMs(cfg.AllowlistPath)
		pveWatcher = watch.NewPVEWatcher(vmIDs)
		dmVM := "100"
		if len(vmIDs) > 0 {
			dmVM = vmIDs[0]
		}
		dm := deadman.NewSwitch(cfg.ServerURL, dmVM, os.Getenv("OZY_FCM_SA_FILE"), os.Getenv("OZY_FCM_TOKENS_FILE"))
		go dm.Run(ctx, deadman.DefaultInterval)

		bgAddr := os.Getenv("OZY_BREAKGLASS_ADDR")
		if bgAddr == "" {
			bgAddr = "100.86.96.123:8443"
		}
		bg := breakglass.NewServer(bgAddr, "/etc/ozyshield/trusted_devices.d", "/etc/ozyshield/owner_totp.secret", dm)
		go func() {
			certFile := os.Getenv("OZY_BREAKGLASS_CERT")
			keyFile := os.Getenv("OZY_BREAKGLASS_KEY")
			srv := &http.Server{Addr: bgAddr, Handler: bg.Handler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second}
			var err error
			if certFile != "" && keyFile != "" {
				err = srv.ListenAndServeTLS(certFile, keyFile)
			} else {
				err = srv.ListenAndServe()
			}
			if err != nil && err != http.ErrServerClosed {
				slog.Warn("breakglass listener stopped", "error", err)
			}
		}()
	} else {
		dockerWatcher = watch.NewDockerWatcher(cfg.DockerProxyURL, cfg.DockerIgnore...)
	}

	go runWatchers(ctx, cfg, collector, diskWatcher, dockerWatcher, pveWatcher)

	// 4. Secondary log tailing source
	limiter := filter.NewRateLimiter(5.0, 0.2, 15*time.Second)
	linesChan := make(chan monitor.LogLine, 100)
	for _, path := range cfg.LogPaths {
		if _, err := os.Stat(path); err == nil {
			go monitor.TailFile(ctx, path, linesChan)
		}
	}

	slog.Info("ozyagent active", "node_id", cfg.NodeID, "mode", cfg.Mode)

	for {
		select {
		case <-ctx.Done():
			slog.Info("shutting down ozyagent")
			return
		case line := <-linesChan:
			if !isActionableError(line.Content) || !limiter.Allow(line.Content) {
				continue
			}
			sanitized := filter.Sanitize(line.Content)
			svc := inferService(line.Path)
			go func(p client.TelemetryPayload) {
				if err := client.Report(ctx, cfg.ServerURL, p); err != nil {
					slog.Warn("failed to report telemetry", "error", err)
				}
			}(client.TelemetryPayload{
				ClientToken: cfg.ClientToken,
				NodeID:      cfg.NodeID,
				LogLine:     sanitized,
				Service:     svc,
				Timestamp:   line.Timestamp,
			})
		}
	}
}

func runWatchers(
	ctx context.Context,
	cfg *config.Config,
	collector *collect.Collector,
	diskW *watch.DiskWatcher,
	dockerW *watch.DockerWatcher,
	pveW *watch.PVEWatcher,
) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var anomalies []watch.Anomaly
			anomalies = append(anomalies, diskW.CheckOnce()...)
			if dockerW != nil {
				if da, err := dockerW.CheckOnce(ctx); err == nil {
					anomalies = append(anomalies, da...)
				} else {
					slog.Warn("docker watcher error", "error", err)
				}
			}
			if pveW != nil {
				anomalies = append(anomalies, pveW.CheckOnce(ctx)...)
			}

			for _, a := range anomalies {
				var ctxLogs string
				if strings.HasPrefix(a.Kind, "docker_") {
					ctxLogs = collector.DockerLogs(ctx, a.Resource)
				} else if a.Kind == "vm_down" {
					ctxLogs = collector.JournalLogs(ctx, "qemu-server")
				}
				err := client.ReportIncident(ctx, cfg.ServerURL, cfg.ClientToken, client.IncidentPayload{
					NodeID:      cfg.NodeID,
					Kind:        a.Kind,
					Resource:    a.Resource,
					LogLine:     a.Summary,
					ContextLogs: ctxLogs,
					Service:     a.Service,
					Timestamp:   time.Now().UTC(),
				})
				if err != nil {
					slog.Warn("failed to report anomaly", "kind", a.Kind, "error", err)
				}
			}
		}
	}
}

func isActionableError(content string) bool {
	lower := strings.ToLower(content)
	// Structured warnings/info often embed an error="..." field; they are not incidents.
	if strings.Contains(lower, "level=warning") || strings.Contains(lower, "level=info") || strings.Contains(lower, "level=debug") {
		return false
	}
	if strings.Contains(lower, "healthcheck failed") || strings.Contains(lower, "failed check for fsverity support") {
		return false
	}
	upper := strings.ToUpper(content)
	return strings.Contains(upper, "ERROR") || strings.Contains(upper, "CRITICAL") || strings.Contains(upper, "FATAL")
}

func inferService(path string) string {
	lower := strings.ToLower(path)
	for _, s := range []string{"nginx", "postgresql", "docker", "mysql", "redis", "mongodb"} {
		if strings.Contains(lower, s) {
			return s
		}
	}
	return "system"
}

func configuredPVEVMs(allowlistPath string) []string {
	raw, err := os.ReadFile(allowlistPath)
	if err == nil {
		if parsed, parseErr := catalog.ParseAllowlist(raw); parseErr == nil && len(parsed.AllowedVMIDs) > 0 {
			return parsed.AllowedVMIDs
		}
	}
	return []string{"100"}
}
