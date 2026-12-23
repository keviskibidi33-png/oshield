package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Config holds central server runtime configuration loaded from environment variables.
type Config struct {
	Port              string
	AdminEmail        string
	AdminPassword     string
	AuthToken         string
	EnableRegister    bool
	DefaultRole       string
	JWTSecret         string
	SessionTimeoutMin int
	SeedData          bool
	DatabaseURL       string
	CORSOrigins       []string
	WebDir            string
	ArtifactDir       string
	RunbookDir        string
	CoolifyAPIURL     string
	CoolifyTokenFile  string
	SMTPHost          string
	SMTPPort          string
	SMTPUser          string
	SMTPPass          string
	SMTPFrom          string
}

// Load reads .env (if present) and populates Config from environment variables.
func Load() *Config {
	loadEnvFile()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" && os.Getenv("POSTGRES_HOST") != "" {
		pgUser := getEnv("POSTGRES_USER", "ozyshield")
		pgPass := getEnv("POSTGRES_PASSWORD", "")
		pgHost := getEnv("POSTGRES_HOST", "localhost")
		pgPort := getEnv("POSTGRES_PORT", "5432")
		pgDB := getEnv("POSTGRES_DB", "ozyshield")
		pgSSL := getEnv("POSTGRES_SSLMODE", "disable")
		dbURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s", pgUser, pgPass, pgHost, pgPort, pgDB, pgSSL)
	}

	corsRaw := getEnv("OZY_CORS_ORIGINS", "https://localhost,capacitor://localhost")
	var corsOrigins []string
	for _, o := range strings.Split(corsRaw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			corsOrigins = append(corsOrigins, o)
		}
	}

	return &Config{
		Port:              getEnv("OZY_PORT", "8080"),
		AdminEmail:        getEnv("OZY_ADMIN_EMAIL", ""),
		AdminPassword:     getEnv("OZY_ADMIN_PASSWORD", ""),
		AuthToken:         getEnv("OZY_AUTH_TOKEN", ""),
		EnableRegister:    getEnv("OZY_ENABLE_REGISTRATION", "false") == "true",
		DefaultRole:       getEnv("OZY_DEFAULT_ROLE", "member"),
		JWTSecret:         getEnv("OZY_JWT_SECRET", ""),
		SessionTimeoutMin: 10,
		SeedData:          getEnv("OZY_SEED_DATA", "false") == "true",
		DatabaseURL:       dbURL,
		CORSOrigins:       corsOrigins,
		WebDir:            getEnv("OZY_WEB_DIR", ""),
		ArtifactDir:       getEnv("OZY_ARTIFACT_DIR", ""),
		RunbookDir:        getEnv("OZY_RUNBOOK_DIR", "/app/runbooks"),
		CoolifyAPIURL:     getEnv("OZY_COOLIFY_API_URL", ""),
		CoolifyTokenFile:  getEnv("OZY_COOLIFY_API_TOKEN_FILE", ""),
		SMTPHost:          getEnv("OZY_SMTP_HOST", ""),
		SMTPPort:          getEnv("OZY_SMTP_PORT", "587"),
		SMTPUser:          getEnv("OZY_SMTP_USER", ""),
		SMTPPass:          getEnv("OZY_SMTP_PASS", ""),
		SMTPFrom:          getEnv("OZY_SMTP_FROM", getEnv("OZY_SMTP_USER", "")),
	}
}

// Validate checks that required security and admin configuration values are present.
func (c *Config) Validate() []string {
	var errs []string
	if c.AdminEmail == "" {
		errs = append(errs, "OZY_ADMIN_EMAIL is required")
	}
	if c.AdminPassword == "" {
		errs = append(errs, "OZY_ADMIN_PASSWORD is required")
	}
	if c.JWTSecret == "" {
		errs = append(errs, "OZY_JWT_SECRET is required")
	}
	return errs
}

func loadEnvFile() {
	f, err := os.Open(".env")
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		value = strings.Trim(value, "\"'")
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
