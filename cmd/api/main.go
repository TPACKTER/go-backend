package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/TPACKTER/go-backend/internal/auth"
	"github.com/TPACKTER/go-backend/internal/config"
	"github.com/TPACKTER/go-backend/internal/database"
	"github.com/TPACKTER/go-backend/internal/httpapi"
	"github.com/TPACKTER/go-backend/internal/task"
	"github.com/TPACKTER/go-backend/migrations"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	// ctx is cancelled on Ctrl+C or when Cloud Run sends SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	verifier, err := newVerifier(ctx, cfg)
	if err != nil {
		return err
	}

	pool, err := database.Connect(ctx, cfg.DatabaseURL, cfg.SimpleProtocol)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Migrate(pool, migrations.FS); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewServer(task.NewPGStore(pool), pool, verifier.Middleware, log),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func newVerifier(ctx context.Context, cfg config.Config) (*auth.Verifier, error) {
	if cfg.SupabaseURL != "" {
		return auth.NewJWKSVerifier(ctx, cfg.SupabaseURL)
	}
	return auth.NewSecretVerifier(cfg.JWTSecret), nil
}
