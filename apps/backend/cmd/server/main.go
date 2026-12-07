package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"

	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	quizapp "wood-learn/backend/internal/app/quiz"
	userapp "wood-learn/backend/internal/app/user"
	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/httpapi"
	knowledgeapi "wood-learn/backend/internal/httpapi/api/knowledge"
	quizapi "wood-learn/backend/internal/httpapi/api/quiz"
	userapi "wood-learn/backend/internal/httpapi/api/user"
	"wood-learn/backend/internal/httpapi/auth"
	"wood-learn/backend/internal/httpapi/binding"
	"wood-learn/backend/internal/infra/document"
	"wood-learn/backend/internal/infra/objectstore"
	"wood-learn/backend/internal/infra/quizai"
	"wood-learn/backend/internal/infra/quizimage"
	"wood-learn/backend/internal/infra/quizstore"
	"wood-learn/backend/internal/infra/semantic"
	"wood-learn/backend/internal/infra/tavily"
	"wood-learn/backend/internal/infra/wechat"
	"wood-learn/backend/internal/pkg/logger"
	"wood-learn/backend/internal/port"
)

func main() {
	configPath := flag.String("config", "config.yml", "path to the server YAML configuration")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, *configPath); err != nil {
		os.Exit(1)
	}
}

func run(ctx context.Context, configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		bootstrap := logger.Module(logger.New(config.AppConfig{}, os.Stderr), "server", "infra")
		bootstrap.Error("failed to load configuration", "event", "server.config_failed", "error", err)
		return err
	}

	log := logger.New(cfg.App, os.Stderr)
	slog.SetDefault(log)
	serverLog := logger.Module(log, "server", "infra")
	e := echo.New()
	e.Logger = log
	e.Validator = binding.NewValidator()
	e.HTTPErrorHandler = httpapi.HTTPErrorHandler
	httpapi.UseRequestLogging(e)

	var registrars []httpapi.RouteRegistrar
	if cfg.Database.DSN != "" {
		startupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		store, err := quizstore.Open(startupCtx, cfg.Database.DSN)
		cancel()
		if err != nil {
			cause := err
			if wrapped := errors.Unwrap(err); wrapped != nil {
				cause = wrapped
			}
			serverLog.Error("failed to initialize database", "event", "server.database_failed",
				"error_type", fmt.Sprintf("%T", cause))
			return err
		}
		defer store.Close()

		var lookup port.WebLookup
		if cfg.Tavily.Enabled && cfg.Tavily.APIKey != "" {
			lookup = tavily.New(cfg.Tavily)
		}
		model := quizai.New(ctx, cfg.LLM, lookup, cfg.Tavily.Timeout)
		knowledgeLog := logger.Module(log, "knowledge", "job")
		var index knowledgeapp.SemanticIndex
		var retrievalTimeout time.Duration
		if cfg.RAG.Enabled {
			index = semantic.New(cfg.RAG)
			if cfg.RAG.Embedding.APIKey != "" {
				retrievalTimeout = cfg.RAG.Timeout
			} else {
				knowledgeLog.Warn("embedding key missing, using keyword retrieval", "event", "knowledge.embedding_key_missing")
			}
		}
		knowledge := knowledgeapp.NewService(store, cfg.Knowledge.MaxDocuments, index, retrievalTimeout, knowledgeLog)
		parser := document.Parser{PDFCommand: cfg.Knowledge.PDFCommand}
		documentWorker := knowledgeapp.NewWorker(store, parser, cfg.Knowledge.Timeout, logger.Module(log, "knowledge", "job"))

		var storage port.ImageStore
		if cfg.R2.Configured() {
			storage = objectstore.NewR2(cfg.R2)
		}
		var images *quizapp.Images
		if cfg.Images.Enabled && cfg.Images.APIKey != "" && storage != nil {
			images = quizapp.NewImages(store, quizimage.NewDashScope(cfg.Images), storage,
				cfg.Images.Timeout, cfg.Images.DailyLimit, cfg.Images.Concurrency)
		}
		quizWorker := quizapp.NewWorker(store, model, knowledge, images, cfg.LLM.Timeout, logger.Module(log, "quiz", "job"))
		workerCtx, stopWorker := context.WithCancel(ctx)
		var workers sync.WaitGroup
		workers.Go(func() { quizWorker.Run(workerCtx) })
		workers.Go(func() { documentWorker.Run(workerCtx) })
		defer func() {
			stopWorker()
			workers.Wait()
		}()

		users := userapp.NewService(store, wechat.New(cfg.WeChat), cfg.WeChat.SessionTTL)
		require := auth.Require(users)
		registrars = append(registrars,
			userapi.NewHandler(users),
			quizapi.NewHandler(quizapp.NewService(store, storage), require),
			knowledgeapi.NewHandler(knowledge, require),
		)
	}
	httpapi.RegisterRouter(e, registrars...)

	server := echo.StartConfig{
		Address:    cfg.HTTP.Address,
		HideBanner: true,
		HidePort:   true,
		ListenerAddrFunc: func(addr net.Addr) {
			serverLog.Info("HTTP server listening", "event", "server.listening",
				"address", addr.String(), "health_only", cfg.Database.DSN == "")
		},
		OnShutdownError: func(err error) {
			serverLog.Error("graceful shutdown failed", "event", "server.shutdown_failed",
				"error_type", fmt.Sprintf("%T", err))
		},
	}
	if err := server.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		serverLog.Error("HTTP server failed", "event", "server.failed",
			"address", cfg.HTTP.Address, "error", err)
		return err
	}
	serverLog.Info("HTTP server stopped", "event", "server.stopped")
	return nil
}
