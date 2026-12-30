package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"cloud/internal/api"
	"cloud/internal/auth"
	"cloud/internal/config"
	"cloud/internal/db"
	"cloud/internal/storage"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "vérifie /api/v1/health sur localhost et quitte avec le code 0 ou 1")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "erreur de configuration : %v\n", err)
		os.Exit(1)
	}

	if *healthcheck {
		os.Exit(runHealthcheck(cfg.Port))
	}

	logger := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	repo, err := db.Open(ctx, cfg.DBPath)
	if err != nil {
		logger.Error("ouverture base de données échouée", "error", err)
		os.Exit(1)
	}
	defer repo.Close()

	store, err := storage.NewLocal(cfg.StorageDir)
	if err != nil {
		logger.Error("initialisation stockage échouée", "error", err)
		os.Exit(1)
	}

	authMgr, err := auth.NewManager(ctx, repo, auth.NewLocalProvider(repo), cfg.SessionHours, cfg.SessionIdleMinutes, cfg.Domain != "")
	if err != nil {
		logger.Error("initialisation authentification échouée", "error", err)
		os.Exit(1)
	}
	if authMgr.SetupPending() {
		fmt.Printf("\n  Première installation : ouvrez votre navigateur sur le port %d.\n  Code d'installation : %s\n\n", cfg.Port, authMgr.SetupCode())
	}

	var bgWg sync.WaitGroup

	// Nettoyage périodique des sessions expirées
	bgWg.Add(1)
	go func() {
		defer bgWg.Done()
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := authMgr.Prune(ctx); err != nil {
					logger.Warn("nettoyage sessions échoué", "error", err)
				}
			}
		}
	}()

	handler := api.NewServer(cfg, repo, store, authMgr, logger)

	// Planificateur de synchronisations (S3 / SFTP / WebDAV)
	bgWg.Add(1)
	go func() {
		defer bgWg.Done()
		handler.StartSyncScheduler(ctx)
	}()

	// Maintenance périodique : purge auto de la corbeille expirée + élagage anciens logs d'audit
	bgWg.Add(1)
	go func() {
		defer bgWg.Done()
		handler.RunMaintenance(ctx)
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				handler.RunMaintenance(ctx)
			}
		}
	}()

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("serveur démarré",
			"port", cfg.Port,
			"dataDir", cfg.DataDir,
			"domain", cfg.Domain,
			"trashRetentionDays", cfg.TrashRetentionDays,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("erreur serveur HTTP", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("arrêt propre en cours…")
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			logger.Error("arrêt serveur incomplet", "error", err)
		}
		doneBg := make(chan struct{})
		go func() {
			bgWg.Wait()
			close(doneBg)
		}()
		select {
		case <-doneBg:
		case <-time.After(5 * time.Second):
			logger.Warn("arrêt des tâches de fond expiré")
		}
	}
}

func runHealthcheck(port int) int {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/v1/health", port))
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
