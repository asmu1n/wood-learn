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

	"github.com/firebase/genkit/go/plugins/postgresql"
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
	"wood-learn/backend/internal/infra/websearch"
	"wood-learn/backend/internal/infra/wechat"
	knowledgerepo "wood-learn/backend/internal/module/knowledge/repo"
	quizrepo "wood-learn/backend/internal/module/quiz/repo"
	userrepo "wood-learn/backend/internal/module/user/repo"
	"wood-learn/backend/internal/pkg/logger"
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

	startupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	db, err := database.OpenPostgres(startupCtx, cfg.Database.DSN)
	defer cancel()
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
	tx := database.NewManager(db.Client)
	userRepo := userrepo.NewUserRepository(tx)
	quizRepo := quizrepo.NewQuizRepository(tx)
	knowledgeRepo := knowledgerepo.NewKnowledgeRepository(tx)

	webClient := websearch.New(cfg.Tavily)
	engine, err := postgresql.NewPostgresEngine(startupCtx, postgresql.WithPool(db.Pool))
	if err != nil {
		serverLog.Error("failed to initialize Genkit PostgreSQL engine", "event", "server.retriever_failed", "error", err)
		return err
	}
	postgresPlugin := &postgresql.Postgres{Engine: engine}
	runtime := llm.NewGenkit(ctx, cfg.LLM, quizworkflow.PromptFS, postgresPlugin)
	storage := objectstore.NewR2(cfg.R2)
	flows, err := quizworkflow.NewFlows(runtime, webClient, cfg.Tavily.Timeout, imagegen.NewImageGenerator(cfg.Images), storage, llm.JSONObjectMode())
	if err != nil {
		serverLog.Error("failed to initialize quiz workflows", "event", "server.quiz_workflow_failed", "error", err)
		return err
	}
	knowledgeLog := logger.Module(log, "knowledge", "job")

	embedder := embedding.NewEmbedder(cfg.RAG)
	indexer, retriever, err := knowledgeapp.DefineRetriever(startupCtx, runtime, postgresPlugin, embedder)
	if err != nil {
		serverLog.Error("failed to initialize document retriever", "event", "server.retriever_failed", "error", err)
		return err
	}
	cancel()
	knowledge := knowledgeapp.NewService(knowledgeRepo, tx, userRepo, quizRepo, document.Parser{}, cfg.Knowledge.Timeout, cfg.Knowledge.MaxDocuments, retriever, cfg.RAG.Timeout, knowledgeLog)
	documentWorker := knowledgeapp.NewWorkerPool(knowledgeRepo, indexer, cfg.RAG.Timeout, knowledgeLog)

	quota := quizapp.NewImageQuota(quizRepo, tx, userRepo)
	imageOpts := quizapp.ImageOptions{
		Timeout:     cfg.Images.Timeout,
		DailyLimit:  cfg.Images.DailyLimit,
		Concurrency: cfg.Images.Concurrency,
	}
	workerOpts := quizapp.WorkerOptions{
		Timeout:           cfg.LLM.Timeout,
		TaskConcurrency:   cfg.Quiz.TaskConcurrency,
		ReportConcurrency: cfg.Quiz.ReportConcurrency,
	}
	quizWorker := quizapp.NewWorker(quizRepo, flows, knowledge, quota, imageOpts,
		workerOpts, logger.Module(log, "quiz", "job"))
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
	httpapi.RegisterRouter(e,
		userapi.Routes(users, require),
		quizapi.Routes(quizapp.NewService(quizRepo, storage, tx, knowledgeRepo), require),
		knowledgeapi.Routes(knowledge, require),
	)

	server := echo.StartConfig{
		Address:    cfg.HTTP.Address,
		HideBanner: true,
		HidePort:   true,
		ListenerAddrFunc: func(addr net.Addr) {
			serverLog.Info("HTTP server listening", "event", "server.listening",
				"address", addr.String())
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
