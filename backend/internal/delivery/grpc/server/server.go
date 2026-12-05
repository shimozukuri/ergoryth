package server

import (
	"errors"
	"fmt"
	"log/slog"
	"net"

	"buf.build/go/protovalidate"
	protovalidateinterceptor "github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/protovalidate"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/grpc/interceptor"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
	"google.golang.org/grpc"
)

type Server struct {
	Server *grpc.Server
	port   int32
}

func New(
	log *slog.Logger,
	port int32,
	leadService leadsv1.LeadServiceServer,
) (*Server, error) {
	validator, err := protovalidate.New()
	if err != nil {
		return nil, fmt.Errorf(
			"create protovalidate validator: %w",
			err,
		)
	}

	server := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptor.Logging(log),
			protovalidateinterceptor.UnaryServerInterceptor(validator),
		),
	)

	leadsv1.RegisterLeadServiceServer(
		server,
		leadService,
	)

	return &Server{
		Server: server,
		port:   port,
	}, nil
}

func NewServerMust(
	log *slog.Logger,
	port int32,
	leadService leadsv1.LeadServiceServer,
) *Server {
	server, err := New(log, port, leadService)
	if err != nil {
		panic(fmt.Errorf("create grpc server: %w", err))
	}

	return server
}

func (s *Server) Serve() error {
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", s.port))
	if err != nil {
		return fmt.Errorf("could not listen on port %d: %w", s.port, err)
	}

	err = s.Server.Serve(listener)
	if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve grpc: %w", err)
	}

	return nil
}

func (s *Server) GracefulStop() {
	s.Server.GracefulStop()
}
