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

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	quizapp "wood-learn/backend/internal/app/quiz"
	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/httpapi"
	quizapi "wood-learn/backend/internal/httpapi/api/quiz"
	"wood-learn/backend/internal/httpapi/binding"
	"wood-learn/backend/internal/infra/quizai"
	"wood-learn/backend/internal/infra/quizstore"
)

func main() {
	configPath := flag.String("config", "config.yml", "path to the server YAML configuration")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, *configPath); err != nil {
		slog.Error("http server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	e := echo.New()
	e.Validator = binding.NewValidator()
	e.HTTPErrorHandler = httpapi.HTTPErrorHandler
	e.Use(middleware.Recover(), middleware.RequestID())

	var registrars []httpapi.RouteRegistrar
	if cfg.MySQLDSN != "" {
		startupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		store, err := quizstore.Open(startupCtx, cfg.MySQLDSN)
		cancel()
		if err != nil {
			return err
		}
		defer store.Close()

		model := quizai.New(ctx, cfg.LLM)
		worker := quizapp.NewWorker(store, model, cfg.LLM.Timeout, e.Logger)
		workerCtx, stopWorker := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			worker.Run(workerCtx)
		}()
		defer func() {
			stopWorker()
			<-done
		}()

		registrars = append(registrars, quizapi.NewHandler(quizapp.NewService(store)))
	}
	httpapi.RegisterRouter(e, registrars...)

	server := echo.StartConfig{Address: cfg.HTTP.Address, HideBanner: true}
	if err := server.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
