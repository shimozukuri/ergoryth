package main

import (
	"context"
	"fmt"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/shimozukuri/ergoryth/backend/internal/application/outbox/worker"
	"github.com/shimozukuri/ergoryth/backend/internal/application/service/lead/command/createlead"
	"github.com/shimozukuri/ergoryth/backend/internal/config"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver"
	grpcserver "github.com/shimozukuri/ergoryth/backend/internal/delivery/grpc/server"
	httpserver "github.com/shimozukuri/ergoryth/backend/internal/delivery/http/server"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/logger"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/notification/email"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/persistence/postgres/pool/pgx"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/persistence/postgres/pool/pgx/outbox"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/persistence/postgres/pool/pgx/transaction"
	"google.golang.org/grpc/reflection"
)

type serveResult struct {
	name string
	err  error
}

func main() {
	cfg := config.NewConfigMust()
	time.Local = cfg.TimeZone

	log := logger.NewLogger(logger.NewConfigMust())

	log.Info("starting application")

	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT, syscall.SIGTERM,
	)
	defer cancel()

	pool, err := pgx.NewExecutor(ctx, pgx.NewConfigMust())
	if err != nil {
		panic(fmt.Errorf("create postgres pool: %w", err))
	}
	defer pool.Close()

	transactionManager := transaction.NewManager(pool)

	createLeadHandler := createlead.NewHandler(transactionManager)

	leadService := leadserviceserver.NewImplementation(createLeadHandler)

	grpcConf := grpcserver.NewConfigMust()
	grpcServer := grpcserver.NewServerMust(
		log,
		grpcConf.Port,
		leadService,
	)

	reflection.Register(grpcServer.Server)

	httpConf := httpserver.NewConfigMust()
	httpServer := httpserver.NewServerMust(
		log,
		pool.Ping,
		httpConf.Port,
		httpConf.ReadHeaderTimeout,
		httpConf.ReadTimeout,
		httpConf.WriteTimeout,
		httpConf.IdleTimeout,
		leadService,
	)

	outboxRepository := outbox.NewRepository(pool)

	emailSender := email.NewSender(email.NewConfigMust())

	outboxWorker, err := worker.NewWorker(
		log,
		outboxRepository,
		emailSender,
		worker.NewConfigMust(),
	)
	if err != nil {
		panic(fmt.Errorf("create outbox worker: %w", err))
	}

	serveErr := make(chan serveResult, 3)

	go func() {
		serveErr <- serveResult{
			name: "grpc",
			err:  grpcServer.Serve(),
		}
	}()

	go func() {
		serveErr <- serveResult{
			name: "http",
			err:  httpServer.Serve(),
		}
	}()

	go func() {
		serveErr <- serveResult{
			name: "outbox worker",
			err:  outboxWorker.Run(ctx),
		}
	}()

	var received int
	var serveFailure error

	select {
	case <-ctx.Done():
		log.Info("received shutdown signal")

	case result := <-serveErr:
		received++

		if result.err != nil {
			serveFailure = fmt.Errorf(
				"%s failed: %w",
				result.name,
				result.err,
			)
		} else if ctx.Err() == nil {
			serveFailure = fmt.Errorf(
				"%s stopped unexpectedly",
				result.name,
			)
		}

		if serveFailure != nil {
			log.Error(
				"component stopped",
				slog.String("component", result.name),
				slog.Any("error", serveFailure),
			)
		}
	}

	cancel()

	log.Info("stopping application")

	grpcStopped := make(chan struct{})

	go func() {
		grpcServer.GracefulStop()
		close(grpcStopped)
	}()

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		_ = httpServer.Close()

		if serveFailure == nil {
			serveFailure = fmt.Errorf("shutdown http server: %w", err)
		}
	}

	select {
	case <-grpcStopped:
	case <-shutdownCtx.Done():
		grpcServer.Server.Stop()
		<-grpcStopped
	}

	shutdownCancel()

	for received < 3 {
		result := <-serveErr
		received++

		if result.err != nil && serveFailure == nil {
			serveFailure = fmt.Errorf(
				"%s server failed: %w",
				result.name,
				result.err,
			)
		}
	}

	if serveFailure != nil {
		panic(serveFailure)
	}

	log.Info("application stopped")
}
