package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr          string
	DataDir       string
	CookieSecure  bool
	SessionTTL    time.Duration
	AdminUsername string
	AdminPassword string
	AgentCAFile   string
}

func Load() Config {
	cfg := Config{
		Addr:          env("SLD_NETWORK_ADDR", "127.0.0.1:8080"),
		DataDir:       env("SLD_NETWORK_DATA_DIR", "./data"),
		CookieSecure:  envBool("SLD_NETWORK_COOKIE_SECURE", true),
		SessionTTL:    8 * time.Hour,
		AdminUsername: env("SLD_NETWORK_ADMIN_USER", "sldadmin"),
		AdminPassword: os.Getenv("SLD_NETWORK_ADMIN_PASSWORD"),
		AgentCAFile:   env("SLD_NETWORK_AGENT_CA_FILE", "/etc/sld-network/caddy-root.pem"),
	}
	if raw := os.Getenv("SLD_NETWORK_SESSION_TTL"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			cfg.SessionTTL = d
		}
	}
	return cfg
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if raw == "" {
		return fallback
	}
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		v, err := strconv.ParseBool(raw)
		if err == nil {
			return v
		}
		return fallback
	}
}
