package main

import (
	"context"
	"fmt"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/shimozukuri/ergoryth/backend/internal/application/service/lead/command/createlead"
	"github.com/shimozukuri/ergoryth/backend/internal/config"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver"
	server2 "github.com/shimozukuri/ergoryth/backend/internal/delivery/grpc/server"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/http/server"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/logger"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/persistence/postgres/pool/pgx"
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

	grpcConf := server2.NewConfigMust()
	grpcServer := server2.NewServerMust(
		log,
		grpcConf.Port,
		leadService,
	)

	reflection.Register(grpcServer.Server)

	httpConf := server.NewConfigMust()
	httpServer := server.NewServerMust(
		log,
		httpConf.Port,
		httpConf.ReadHeaderTimeout,
		httpConf.ReadTimeout,
		httpConf.WriteTimeout,
		httpConf.IdleTimeout,
		leadService,
	)

	serveErr := make(chan serveResult, 1)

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

	var received int
	var serveFailure error

	select {
	case <-ctx.Done():
		log.Info("received shutdown signal")

	case result := <-serveErr:
		received++

		if result.err != nil {
			serveFailure = fmt.Errorf(
				"%s server failed: %w",
				result.name,
				result.err,
			)
		} else {
			serveFailure = fmt.Errorf(
				"%s server stopped unexpectedly",
				result.name,
			)
		}

		log.Error("server stopped", slog.String("server", result.name))
	}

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

	shutdownCancel()

	<-grpcStopped

	for received < 2 {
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
