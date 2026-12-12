package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/api"
	"github.com/withcoresystem/sld-network/internal/server/auth"
	"github.com/withcoresystem/sld-network/internal/server/config"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "admin-reset", "reset-admin":
			runAdminResetCLI(os.Args[2:])
			return
		case "status":
			runStatusCLI(os.Args[2:])
			return
		}
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg := config.Load()
	if err := store.ApplyPendingRestore(cfg.DataDir); err != nil {
		logger.Error("apply pending restore", "error", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		logger.Error("data dir", "error", err)
		os.Exit(1)
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "sld-network.db"))
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer st.Close()

	ctx := context.Background()
	if err := st.SeedRBAC(ctx); err != nil {
		logger.Error("seed rbac", "error", err)
		os.Exit(1)
	}
	if err := ensureAdmin(ctx, st, cfg, logger); err != nil {
		logger.Error("bootstrap admin", "error", err)
		os.Exit(1)
	}

	app := api.New(st, cfg, logger)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	app.StartPrintWorker(workerCtx)
	app.StartPrintScheduler(workerCtx)
	app.StartConnectorHealth(workerCtx)
	app.StartNotificationSender(workerCtx)
	app.StartMaintenanceScheduler(workerCtx)
	app.StartAgentMonitor(workerCtx)
	app.StartPrinterMonitor(workerCtx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("sld-network listening", "addr", cfg.Addr, "data_dir", cfg.DataDir, "version", api.Version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server", "error", err)
			os.Exit(1)
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals
	stopWorker()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown", "error", err)
	}
}

func ensureAdmin(ctx context.Context, st *store.Store, cfg config.Config, logger *slog.Logger) error {
	n, err := st.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	password := cfg.AdminPassword
	generated := false
	if password == "" {
		password, err = store.RandomToken(12)
		if err != nil {
			return err
		}
		generated = true
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	user, err := st.CreateUser(ctx, store.CreateUserInput{
		Username: cfg.AdminUsername, DisplayName: "Administrator",
		PasswordHash: hash, Roles: []string{"admin"}, PrimaryRole: "admin",
	}, "", "")
	if err != nil {
		return err
	}
	if generated {
		fmt.Fprintf(os.Stderr, "\nSLD-Network initial admin created\n  username: %s\n  password: %s\n  change this password after login\n\n",
			user.Username, password)
	}
	logger.Info("initial admin created", "username", user.Username)
	return nil
}
