package main

import (
	"GeoZoneIndexService/config"
	"GeoZoneIndexService/db/postgres"
	"GeoZoneIndexService/internal/geozoneinit"
	"GeoZoneIndexService/internal/httpapi"
	"GeoZoneIndexService/internal/index"
	"GeoZoneIndexService/internal/usecase"
	"GeoZoneIndexService/internal/zonestore"
	pkglogger "GeoZoneIndexService/pkg/logger"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	// ---- config ----
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", slog.String("err", err.Error()))
		os.Exit(1)
	}

	// ---- logger ----
	appLog, closeFn, err := pkglogger.New(pkglogger.Options{
		Level:       cfg.Log.Level,
		Format:      cfg.Log.Format,
		AddSource:   cfg.Log.AddSource,
		FileEnabled: cfg.Log.File.Enabled,
		FilePath:    cfg.Log.File.Path,
	})
	if err != nil {
		slog.Error("logger init failed", slog.String("err", err.Error()))
		os.Exit(1)
	}
	defer func() { _ = closeFn() }()

	slog.SetDefault(appLog)

	appLog.Info("service bootstrap",
		slog.String("server_host", cfg.Server.Host),
		slog.Int("server_port", cfg.Server.Port),
	)
	db, err := postgres.NewPGPool(context.Background(), cfg.Postgres.Dsn()) // just test connection
	if err != nil {
		appLog.Error("postgres connect failed", slog.String("err", err.Error()))
		//os.Exit(1)
	}

	// ---- deps ----
	store := zonestore.NewMemoryStore(appLog)
	idxMgr := index.NewIndexManager(appLog)
	svc := usecase.New(store, idxMgr, appLog)

	err = geozoneinit.New(db, svc, appLog).InitAll(context.Background())
	if err != nil {
		appLog.Error("geozone init failed", slog.String("err", err.Error()))
		//os.Exit(1)
	}

	// ---- http ----
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := httpapi.New(svc, httpapi.Options{
		Addr:   addr,
		Logger: appLog,
	})

	// apply timeouts (если твой httpapi.Server это позволяет; если нет — см. ниже)
	// Я предполагаю что внутри httpapi.Server хранится *http.Server как httpServer
	// и мы можем выставить timeouts через метод (лучше), но если его нет, то можно добавить.
	_ = cfg // уже использовали

	// graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Start(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	appLog.Info("http server started", slog.String("addr", addr))

	select {
	case <-ctx.Done():
		appLog.Info("shutdown signal received")
	case err := <-errCh:
		appLog.Error("http server error", slog.String("err", err.Error()))
	}

	// если у httpapi.Server Shutdown() без ctx
	if err := srv.Shutdown(); err != nil {
		appLog.Error("http shutdown failed", slog.String("err", err.Error()))
	} else {
		appLog.Info("http shutdown ok")
	}

	appLog.Info("service stopped")
}
