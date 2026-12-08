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
	quizworkflow "wood-learn/backend/internal/app/quiz/workflow"
	userapp "wood-learn/backend/internal/app/user"
	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/httpapi"
	knowledgeapi "wood-learn/backend/internal/httpapi/api/knowledge"
	quizapi "wood-learn/backend/internal/httpapi/api/quiz"
	userapi "wood-learn/backend/internal/httpapi/api/user"
	"wood-learn/backend/internal/httpapi/binding"
	httpmw "wood-learn/backend/internal/httpapi/middleware"
	"wood-learn/backend/internal/infra/database"
	"wood-learn/backend/internal/infra/document"
	"wood-learn/backend/internal/infra/embedding"
	"wood-learn/backend/internal/infra/imagegen"
	"wood-learn/backend/internal/infra/llm"
	"wood-learn/backend/internal/infra/objectstore"
	"wood-learn/backend/internal/infra/tavily"
	"wood-learn/backend/internal/infra/wechat"
	knowledgerepo "wood-learn/backend/internal/module/knowledge/repo"
	"wood-learn/backend/internal/module/knowledge/repo/semantic"
	quizrepo "wood-learn/backend/internal/module/quiz/repo"
	userrepo "wood-learn/backend/internal/module/user/repo"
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
	// 未匹配的 API 继续走 404，受保护分组只鉴权已注册的路由。
	e := echo.NewWithConfig(echo.Config{NoGroupAutoRegister404Routes: true})
	e.Logger = log
	e.Validator = binding.NewValidator()
	e.HTTPErrorHandler = httpapi.HTTPErrorHandler
	httpapi.UseRequestLogging(e)

	var registrars []httpapi.RouteRegistrar
	if cfg.Database.DSN != "" {
		startupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		db, err := database.OpenPostgres(startupCtx, cfg.Database.DSN)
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
		defer db.Close()
		tx := database.NewManager(db)
		userRepo := userrepo.NewUserRepository(tx)
		quizRepo := quizrepo.NewQuizRepository(tx)
		knowledgeRepo := knowledgerepo.NewKnowledgeRepository(tx)

		var lookup port.WebLookup
		if cfg.Tavily.Enabled && cfg.Tavily.APIKey != "" {
			lookup = tavily.New(cfg.Tavily)
		}
		runtime := llm.NewGenkit(ctx, cfg.LLM, quizworkflow.PromptFS)
		flows, err := quizworkflow.NewFlows(runtime, lookup, cfg.Tavily.Timeout, llm.JSONObjectMode())
		if err != nil {
			serverLog.Error("failed to initialize quiz workflows", "event", "server.quiz_workflow_failed", "error", err)
			return err
		}
		knowledgeLog := logger.Module(log, "knowledge", "job")
		var index knowledgeapp.SemanticIndex
		var retrievalTimeout time.Duration
		if cfg.RAG.Enabled {
			if cfg.RAG.Embedding.APIKey != "" {
				index = knowledgeapp.NewRetriever(embedding.NewDashScope(cfg.RAG), semantic.New(tx))
				retrievalTimeout = cfg.RAG.Timeout
			} else {
				knowledgeLog.Warn("embedding key missing, using keyword retrieval", "event", "knowledge.embedding_key_missing")
			}
		}
		knowledge := knowledgeapp.NewService(knowledgeRepo, tx, userRepo, quizRepo, cfg.Knowledge.MaxDocuments, index, retrievalTimeout, knowledgeLog)
		parser := document.Parser{PDFCommand: cfg.Knowledge.PDFCommand}
		documentWorker := knowledgeapp.NewWorker(knowledgeRepo, parser, cfg.Knowledge.Timeout, logger.Module(log, "knowledge", "job"))

		var storage port.ImageStore
		if cfg.R2.Configured() {
			storage = objectstore.NewR2(cfg.R2)
		}
		var images *quizapp.Images
		if cfg.Images.Enabled && cfg.Images.APIKey != "" && storage != nil {
			quota := quizapp.NewImageQuota(quizRepo, tx, userRepo)
			images = quizapp.NewImages(quota, imagegen.NewDashScope(cfg.Images), storage, flows.RenderImagePrompt,
				cfg.Images.Timeout, cfg.Images.DailyLimit, cfg.Images.Concurrency)
		}
		quizWorker := quizapp.NewWorker(quizRepo, flows, knowledge, images, cfg.LLM.Timeout, logger.Module(log, "quiz", "job"))
		workerCtx, stopWorker := context.WithCancel(ctx)
		var workers sync.WaitGroup
		workers.Go(func() { quizWorker.Run(workerCtx) })
		workers.Go(func() { documentWorker.Run(workerCtx) })
		defer func() {
			stopWorker()
			workers.Wait()
		}()

		users := userapp.NewService(userRepo, wechat.New(cfg.WeChat), cfg.WeChat.SessionTTL)
		require := httpmw.AuthRequired(users)
		registrars = append(registrars,
			userapi.Routes(users, require),
			quizapi.Routes(quizapp.NewService(quizRepo, storage, tx, userRepo, knowledgeRepo, quizWorker.Wake), require),
			knowledgeapi.Routes(knowledge, require),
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
