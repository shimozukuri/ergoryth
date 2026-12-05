package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"buf.build/go/protovalidate"
	protovalidateinterceptor "github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/protovalidate"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/not-for-prod/clay/transport"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/http/middleware"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
)

type Server struct {
	Server *http.Server
}

func New(
	log *slog.Logger,
	port int32,
	readHeaderTimeout time.Duration,
	readTimeout time.Duration,
	writeTimeout time.Duration,
	idleTimeout time.Duration,
	leadService leadsv1.LeadServiceServer,
) (*Server, error) {
	validator, err := protovalidate.New()
	if err != nil {
		return nil, fmt.Errorf(
			"create protovalidate validator: %w",
			err,
		)
	}

	interceptor := protovalidateinterceptor.UnaryServerInterceptor(
		validator,
	)

	serviceDesc := leadsv1.NewLeadServiceServiceDesc(leadService)

	serviceDesc.Apply(
		transport.WithUnaryInterceptor(interceptor),
	)

	mux := runtime.NewServeMux(
		runtime.WithErrorHandler(ErrorHandler),
	)

	handler := middleware.ChainMiddlewares(
		mux,
		middleware.RequestID(),
		middleware.Logger(log),
		middleware.Trace(),
	)

	if err := serviceDesc.RegisterHTTP(
		context.Background(),
		mux,
	); err != nil {
		return nil, fmt.Errorf(
			"register http handlers: %w",
			err,
		)
	}

	return &Server{
		Server: &http.Server{
			Addr:              fmt.Sprintf(":%d", port),
			Handler:           handler,
			ReadHeaderTimeout: readHeaderTimeout,
			ReadTimeout:       readTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       idleTimeout,
		},
	}, nil
}

func NewServerMust(
	log *slog.Logger,
	port int32,
	readHeaderTimeout time.Duration,
	readTimeout time.Duration,
	writeTimeout time.Duration,
	idleTimeout time.Duration,
	leadService leadsv1.LeadServiceServer,
) *Server {
	server, err := New(
		log,
		port,
		readHeaderTimeout,
		readTimeout,
		writeTimeout,
		idleTimeout,
		leadService,
	)
	if err != nil {
		panic(fmt.Errorf("create http server: %w", err))
	}

	return server
}

func (s *Server) Serve() error {
	err := s.Server.ListenAndServe()

	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}

	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	if err := s.Server.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}

	return nil
}

func (s *Server) Close() error {
	if err := s.Server.Close(); err != nil {
		return fmt.Errorf("close http server: %w", err)
	}

	return nil
}
