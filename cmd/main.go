package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"project/internal/api/handler"
	"project/internal/config"
	"project/internal/repository/minio"
	"project/internal/repository/postgres"
	"project/internal/repository/redis"
	"project/internal/services/allergens"
	"project/internal/services/analytics"
	"project/internal/services/auth"
	"project/internal/services/catalog"
	"project/internal/services/dishrules"
	"project/internal/services/ingredients"
	"project/internal/services/media"
	"project/internal/services/menu"
	"project/internal/services/promotions"
	"project/internal/services/showcase"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("application failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("main.run.loadConfig: %w", err)
	}

	postgresRepo, err := postgres.New(&cfg.Postgres)
	if err != nil {
		return fmt.Errorf("main.run.connectPostgres: %w", err)
	}
	defer func() {
		if err := postgresRepo.Close(); err != nil {
			logger.Error("failed to close postgres", "error", err)
		}
	}()
	logger.Info("connected to postgres")

	redisRepo, err := redis.New(&cfg.Redis)
	if err != nil {
		return fmt.Errorf("main.run.connectRedis: %w", err)
	}
	defer func() {
		if err := redisRepo.Close(); err != nil {
			logger.Error("failed to close redis", "error", err)
		}
	}()
	logger.Info("connected to redis")

	minioRepo, err := minio.New(&cfg.Minio)
	if err != nil {
		return fmt.Errorf("main.run.connectMinio: %w", err)
	}
	logger.Info("connected to minio")

	menuService := menu.New(postgresRepo, logger)
	showcaseService := showcase.New(postgresRepo)
	authService := auth.New(postgresRepo, redisRepo, cfg.Admin.SessionTTL)
	catalogService := catalog.New(postgresRepo)
	mediaService := media.New(postgresRepo, minioRepo, logger)

	apiHandler := handler.New(handler.Dependencies{
		Menu: menuService, Showcase: showcaseService,
		Admin: authService, Dishes: catalogService, Categories: catalogService,
		Allergens:   allergens.New(postgresRepo),
		Ingredients: ingredients.New(postgresRepo),
		Promotions:  promotions.New(postgresRepo),
		Media:       mediaService,
		Analytics:   analytics.New(postgresRepo),
	}, cfg.Admin, logger)

	server := &http.Server{
		Addr:              net.JoinHostPort("", cfg.App.Port),
		Handler:           apiHandler.InitRouters(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("main.run.listenHTTP: %w", err)
	}

	var workers sync.WaitGroup
	workers.Go(func() { runDailyViewsRefresh(ctx, postgresRepo, logger) })
	defer func() {
		stop()
		workers.Wait()
	}()

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.Serve(listener)
	}()
	logger.Info("http server started", "address", server.Addr)

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("main.run.serveHTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("application stopping")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		if closeErr := server.Close(); closeErr != nil {
			logger.Error("failed to close http server", "error", closeErr)
		}
		return fmt.Errorf("main.run.shutdownHTTP: %w", err)
	}
	if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("main.run.serveHTTP: %w", err)
	}
	logger.Info("http server stopped")
	return nil
}

func runDailyViewsRefresh(ctx context.Context, repo *postgres.PostgresRepository, logger *slog.Logger) {
	for ctx.Err() == nil {
		day := dishrules.MoscowDay(time.Now())
		next := day.AddDate(0, 0, 1)
		if err := repo.RefreshDailyDishViews(ctx, day); err != nil && ctx.Err() == nil {
			logger.Error("failed to refresh daily dish views", "error", err)
			next = time.Now().Add(time.Minute)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
	}
}
