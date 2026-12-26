package config

import (
	"flag"
	"os"
	"strings"
)

// Config holds the configuration settings for the agent.
type Config struct {
	ClientToken    string
	NodeID         string
	LogPaths       []string
	ServerURL      string
	Mode           string // "docker" or "pve"
	AllowlistPath  string
	DockerProxyURL string
	DockerIgnore   []string
	DiskPaths      []string
	AgentVersion   string
	PVETokenFile   string
	PVEAPIURL      string
	PVECAFile      string
	ActivitySince  string
}

// LoadConfig merges configuration from environment variables and command line flags.
func LoadConfig() *Config {
	cfg := &Config{
		AgentVersion: "0.9.0",
	}

	tokenFlag := flag.String("token", "", "OzyShield Client Token")
	nodeFlag := flag.String("node", "", "Unique Node ID")
	pathsFlag := flag.String("paths", "", "Comma-separated list of log paths to monitor")
	serverFlag := flag.String("server", "http://localhost:8080", "Central OzyShield server URL")
	modeFlag := flag.String("mode", "docker", "Agent mode: docker or pve")
	allowlistFlag := flag.String("allowlist", "/etc/ozyshield/allowlist.yaml", "Path to local allowlist.yaml")
	dockerProxyFlag := flag.String("docker-proxy", "http://127.0.0.1:2375", "Read-only docker-socket-proxy URL")
	flag.Parse()

	cfg.ClientToken = getEnvOr("OZY_CLIENT_TOKEN", *tokenFlag)
	cfg.NodeID = getEnvOr("OZY_NODE_ID", *nodeFlag)
	if cfg.NodeID == "" {
		if hostname, err := os.Hostname(); err == nil {
			cfg.NodeID = hostname
		} else {
			cfg.NodeID = "unknown-node"
		}
	}

	pathsStr := getEnvOr("OZY_LOG_PATHS", *pathsFlag)
	if pathsStr != "" {
		for _, p := range strings.Split(pathsStr, ",") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				cfg.LogPaths = append(cfg.LogPaths, trimmed)
			}
		}
	}
	if len(cfg.LogPaths) == 0 {
		if os.PathSeparator == '/' {
			cfg.LogPaths = []string{"/var/log/syslog"}
		} else {
			cfg.LogPaths = []string{"C:\\Windows\\Temp\\ozy.log"}
		}
	}

	cfg.ServerURL = getEnvOr("OZY_SERVER_URL", *serverFlag)
	cfg.Mode = getEnvOr("OZY_AGENT_MODE", *modeFlag)
	cfg.AllowlistPath = getEnvOr("OZY_ALLOWLIST_PATH", *allowlistFlag)
	cfg.DockerProxyURL = getEnvOr("OZY_DOCKER_PROXY_URL", *dockerProxyFlag)
	ignoreRaw := getEnvOr("OZY_DOCKER_IGNORE", "migrate-0pboiuff7gplej5gp6nf6my4,61d9a302271f_ozymem-server")
	for _, p := range strings.Split(ignoreRaw, ",") {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			cfg.DockerIgnore = append(cfg.DockerIgnore, trimmed)
		}
	}

	diskRaw := getEnvOr("OZY_DISK_PATHS", "/,/var/lib/docker")
	for _, p := range strings.Split(diskRaw, ",") {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			cfg.DiskPaths = append(cfg.DiskPaths, trimmed)
		}
	}

	cfg.PVETokenFile = getEnvOr("OZY_PVE_TOKEN_FILE", "/etc/ozyshield/pve-audit.token")
	cfg.PVEAPIURL = getEnvOr("OZY_PVE_API_URL", "https://127.0.0.1:8006")
	cfg.PVECAFile = getEnvOr("OZY_PVE_CA_FILE", "/etc/ozyshield/pve-root-ca.pem")
	cfg.ActivitySince = getEnvOr("OZY_ACTIVITY_SINCE", "7 days ago")

	return cfg
}

func getEnvOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
