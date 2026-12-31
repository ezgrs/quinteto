package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"ezgrs/quinteto/server/internal/adapters"
	"ezgrs/quinteto/server/internal/gameplay"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8080", "endereço HTTP")
	web := flag.String("web", "../web/dist", "diretório do frontend compilado")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	databaseURL, err := adapters.DatabaseURL()
	if err != nil {
		logger.Error("database.config_failed", "error", err)
		os.Exit(1)
	}
	startup, cancelStartup := context.WithTimeout(ctx, 15*time.Second)
	catalog, err := adapters.LoadPostgresCatalog(startup, databaseURL)
	cancelStartup()
	if err != nil {
		logger.Error("catalog.load_failed", "error", err)
		os.Exit(1)
	}
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		logger.Error("calendar.load_failed", "error", err)
		os.Exit(1)
	}
	game := gameplay.NewService(catalog, time.Now, zone)
	server := &http.Server{
		Addr: *address, Handler: adapters.NewHTTPHandler(game, *web, logger),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
	}

	go monitorCalendar(ctx, game, logger)
	exited := make(chan error, 1)
	go func() {
		logger.Info("server.listening", "address", *address)
		exited <- server.ListenAndServe()
	}()

	select {
	case err := <-exited:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server.failed", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			logger.Error("server.shutdown_failed", "error", err)
			os.Exit(1)
		}
	}
}

func monitorCalendar(ctx context.Context, game *gameplay.Service, logger *slog.Logger) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		if days := game.ScheduledDays(); days < 7 {
			logger.Warn("catalog.low_coverage", "days_scheduled", days, "minimum", 7)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
