package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/config"
	"github.com/withcoresystem/sld-network/internal/server/store"
	"github.com/withcoresystem/sld-network/internal/version"
	_ "modernc.org/sqlite"
)

type statusOutput struct {
	Version string             `json:"version"`
	DataDir string             `json:"dataDir"`
	Backup  store.BackupStatus `json:"backup"`
}

// runStatusCLI prints a small, non-secret status document for local operators
// and the Cockpit module. It opens the database read-only so it is safe to run
// while sld-network is serving traffic.
func runStatusCLI(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	dataDir := fs.String("data-dir", "", "data directory (defaults to SLD_NETWORK_DATA_DIR or ./data)")
	asJSON := fs.Bool("json", true, "write JSON")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: sld-network status [--json] [--data-dir <dir>]")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)

	dir := *dataDir
	if dir == "" {
		dir = config.Load().DataDir
	}
	dbPath := filepath.Join(dir, "sld-network.db")
	if _, err := os.Stat(dbPath); err != nil {
		fmt.Fprintf(os.Stderr, "open database: %v\n", err)
		os.Exit(1)
	}
	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open database: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	backup, err := store.ReadBackupStatus(ctx, db)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read backup status: %v\n", err)
		os.Exit(1)
	}
	out := statusOutput{Version: version.Version, DataDir: dir, Backup: backup}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(os.Stderr, "write status: %v\n", err)
			os.Exit(1)
		}
		return
	}
	fmt.Printf("version: %s\ndata:    %s\n", out.Version, out.DataDir)
	fmt.Printf("backup:  configured=%t enabled=%t protocol=%s repo=%s cron=%s\n",
		backup.Configured, backup.Enabled, backup.Protocol, backup.RepoPath, backup.Cron)
	if backup.LastRun != nil {
		fmt.Printf("last:    %s %s at %s (%d ms)\n",
			backup.LastRun.Status, backup.LastRun.FileName, backup.LastRun.CreatedAt, backup.LastRun.DurationMS)
		if backup.LastRun.Error != "" {
			fmt.Printf("error:   %s\n", backup.LastRun.Error)
		}
	}
}
