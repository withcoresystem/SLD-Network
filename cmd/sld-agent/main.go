package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/withcoresystem/sld-network/internal/agent"
)

func main() {
	configPath := flag.String("config", defaultConfigPath(), "agent config file")
	flag.Parse()
	raw, err := os.ReadFile(*configPath)
	if err != nil {
		log.Fatalf("read config: %v", err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var cfg agent.Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		log.Fatalf("parse config: %v", err)
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = defaultWorkDir()
	}
	instance, err := agent.New(cfg)
	if err != nil {
		log.Fatalf("agent: %v", err)
	}
	log.Printf("sld-agent %s starting (server %s, work %s)", agent.Version, cfg.ServerURL, cfg.WorkDir)
	if err := runPlatform(func(ctx context.Context) error { return instance.Run(ctx) }); err != nil {
		log.Fatalf("agent stopped: %v", err)
	}
}

func defaultConfigPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "SLD-Agent", "config.json")
	}
	return "/etc/sld-agent/config.json"
}

func defaultWorkDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "SLD-Agent", "data")
	}
	return "/var/lib/sld-agent"
}
