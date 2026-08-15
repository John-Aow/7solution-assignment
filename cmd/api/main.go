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

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	httpadapter "usermanagement/internal/adapters/http"
	mongoadapter "usermanagement/internal/adapters/mongo"
	"usermanagement/internal/application"
	"usermanagement/internal/config"
	"usermanagement/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("load configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		logger.Error("connect mongodb", "error", err)
		os.Exit(1)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	if err := client.Ping(ctx, nil); err != nil {
		logger.Error("ping mongodb", "error", err)
		os.Exit(1)
	}

	repository := mongoadapter.NewUserRepository(client.Database(cfg.MongoDatabase))
	if err := repository.EnsureIndexes(ctx); err != nil {
		logger.Error("ensure indexes", "error", err)
		os.Exit(1)
	}
	if cfg.DefaultAdminEmail != "" {
		if err := application.EnsureDefaultAdmin(ctx, repository, cfg.DefaultAdminEmail, cfg.DefaultAdminPassword); err != nil {
			logger.Error("ensure default admin", "error", err)
			os.Exit(1)
		}
	}
	users := application.NewUserService(repository)
	tokens := application.NewTokenService(cfg.JWTAccessSecret, cfg.JWTRefreshSecret, cfg.JWTExpiration, cfg.JWTRefreshExpiration)
	auth := application.NewAuthService(repository, tokens)
	handler := httpadapter.NewHandler(users, auth, tokens)

	go worker.LogUserCount(ctx, repository, logger, 10*time.Second)
	server := &http.Server{Addr: ":" + cfg.HTTPPort, Handler: httpadapter.Logging(logger, handler.Router()), ReadHeaderTimeout: 5 * time.Second}

	errCh := make(chan error, 1)
	go func() { errCh <- server.ListenAndServe() }()
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown server", "error", err)
		}
	}
}
