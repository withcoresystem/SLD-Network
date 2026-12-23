package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/withcoresystem/sld-network/internal/server/auth"
	"github.com/withcoresystem/sld-network/internal/server/config"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

// runAdminResetCLI restores or creates an administrator account offline.
func runAdminResetCLI(args []string) {
	fs := flag.NewFlagSet("admin-reset", flag.ExitOnError)
	username := fs.String("username", "sldadmin", "administrator username")
	password := fs.String("password", "", "new password (generated when empty)")
	dataDir := fs.String("data-dir", "", "data directory (defaults to SLD_NETWORK_DATA_DIR or ./data)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: sld-network admin-reset --username sldadmin --password <new-password> [--data-dir <dir>]")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Run while SLD-Network is stopped. Re-enables the account, assigns the admin")
		fmt.Fprintln(os.Stderr, "role, resets the password and clears existing sessions.")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)
	dir := *dataDir
	if dir == "" {
		dir = config.Load().DataDir
	}
	pass := *password
	generated := false
	if pass == "" {
		var err error
		pass, err = store.RandomToken(16)
		if err != nil {
			fmt.Fprintf(os.Stderr, "generate password: %v\n", err)
			os.Exit(1)
		}
		generated = true
	}
	hash, err := auth.HashPassword(pass)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hash password: %v\n", err)
		os.Exit(1)
	}
	st, err := store.Open(dir + "/sld-network.db")
	if err != nil {
		fmt.Fprintf(os.Stderr, "open store: %v\n", err)
		os.Exit(1)
	}
	defer st.Close()
	if err := st.SeedRBAC(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "seed rbac: %v\n", err)
		os.Exit(1)
	}
	user, err := st.ResetAdmin(context.Background(), *username, hash)
	if err != nil {
		fmt.Fprintf(os.Stderr, "reset admin: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("administrator reset: %s (%s)\n", user.Username, user.ID)
	if generated {
		fmt.Printf("generated password: %s\n", pass)
	}
}
