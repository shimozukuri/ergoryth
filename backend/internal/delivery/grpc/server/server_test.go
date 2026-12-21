//go:build integration

package server_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/shimozukuri/ergoryth/backend/internal/application/service/lead/command/createlead"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver/mocks"
	grpcserver "github.com/shimozukuri/ergoryth/backend/internal/delivery/grpc/server"
	"github.com/shimozukuri/ergoryth/backend/internal/domain/entity/lead"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	grpcgo "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func strPtr(value string) *string {
	return &value
}

func newTestClient(
	t *testing.T,
	service leadsv1.LeadServiceServer,
) leadsv1.LeadServiceClient {
	t.Helper()

	log := slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)

	server, err := grpcserver.New(log, 0, service)
	require.NoError(t, err)

	listener := bufconn.Listen(1024 * 1024)

	go func() {
		_ = server.Server.Serve(listener)
	}()

	var conn *grpcgo.ClientConn

	t.Cleanup(func() {
		if conn != nil {
			_ = conn.Close()
		}

		server.GracefulStop()
		_ = listener.Close()
	})

	conn, err = grpcgo.NewClient(
		"passthrough:///bufnet",
		grpcgo.WithContextDialer(
			func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.Dial()
			},
		),
		grpcgo.WithTransportCredentials(
			insecure.NewCredentials(),
		),
	)
	require.NoError(t, err)

	return leadsv1.NewLeadServiceClient(conn)
}

func TestServer_CreateLead_Validation(t *testing.T) {
	tests := []struct {
		name    string
		request *leadsv1.CreateLeadRequest
	}{
		{
			name: "name too short",
			request: &leadsv1.CreateLeadRequest{
				Name:  "J",
				Email: strPtr("john@example.com"),
			},
		},
		{
			name: "invalid email",
			request: &leadsv1.CreateLeadRequest{
				Name:  "John Doe",
				Email: strPtr("invalid-email"),
				Phone: strPtr("71234567890"),
			},
		},
		{
			name: "invalid phone",
			request: &leadsv1.CreateLeadRequest{
				Name:  "John Doe",
				Email: strPtr("john@example.com"),
				Phone: strPtr("123"),
			},
		},
		{
			name: "contact is required",
			request: &leadsv1.CreateLeadRequest{
				Name: "John Doe",
			},
		},
		{
			name: "company too long",
			request: &leadsv1.CreateLeadRequest{
				Name:    "John Doe",
				Email:   strPtr("john@example.com"),
				Company: strPtr(strings.Repeat("a", 151)),
			},
		},
		{
			name: "message too long",
			request: &leadsv1.CreateLeadRequest{
				Name:    "John Doe",
				Email:   strPtr("john@example.com"),
				Message: strPtr(strings.Repeat("a", 2001)),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := mocks.NewCreateLeadHandler(t)

			implementation := leadserviceserver.NewImplementation(
				handler,
			)

			client := newTestClient(t, implementation)

			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			defer cancel()

			_, err := client.CreateLead(ctx, tt.request)

			require.Error(t, err)

			require.Equal(
				t,
				codes.InvalidArgument,
				status.Code(err),
			)

			handler.AssertNotCalled(
				t,
				"Handle",
				mock.Anything,
				mock.Anything,
			)
		})
	}
}

func TestServer_CreateLead_ValidRequest(t *testing.T) {
	handler := mocks.NewCreateLeadHandler(t)

	var id lead.ID

	command := createlead.Command{
		Name:    "John Doe",
		Company: "Example",
		Email:   strPtr("john@example.com"),
		Phone:   strPtr("71234567890"),
		Message: "Hello World",
	}

	handler.
		On("Handle", mock.Anything, command).
		Return(id, nil).
		Once()

	implementation := leadserviceserver.NewImplementation(handler)

	client := newTestClient(t, implementation)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	req := &leadsv1.CreateLeadRequest{
		Name:    "John Doe",
		Company: strPtr("Example"),
		Email:   strPtr("john@example.com"),
		Phone:   strPtr("71234567890"),
		Message: strPtr("Hello World"),
	}

	resp, err := client.CreateLead(ctx, req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.GetLeadId())
	require.NotNil(t, resp.GetLeadId().GetValue())

	assert.Equal(
		t,
		id.String(),
		resp.GetLeadId().GetValue().GetValue(),
	)
}
