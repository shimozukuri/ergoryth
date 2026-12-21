//go:build functional

package tests

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gavv/httpexpect/v2"
	httpserver "github.com/shimozukuri/ergoryth/backend/internal/delivery/http/server"
	commonleadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/common/leads/v1"
	commonv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/common/v1"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
	"github.com/stretchr/testify/require"
)

const (
	createLeadPath = "/api/v1/leads"

	requestID = "550e8400-e29b-41d4-a716-446655440000"
	leadID    = "550e8400-e29b-41d4-a716-446655440001"
)

type testLeadService struct {
	leadsv1.UnimplementedLeadServiceServer

	calls int
}

func (s *testLeadService) CreateLead(
	_ context.Context,
	_ *leadsv1.CreateLeadRequest,
) (*leadsv1.CreateLeadResponse, error) {
	s.calls++

	return &leadsv1.CreateLeadResponse{
		LeadId: &commonleadsv1.ID{
			Value: &commonv1.UUID{
				Value: leadID,
			},
		},
	}, nil
}

func newHTTPExpect(
	t *testing.T,
	service *testLeadService,
) *httpexpect.Expect {
	t.Helper()

	log := slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)

	ping := func(_ context.Context) error {
		return nil
	}

	server, err := httpserver.New(
		log,
		ping,
		0,
		5*time.Second,
		10*time.Second,
		10*time.Second,
		60*time.Second,
		service,
	)
	require.NoError(t, err)

	testServer := httptest.NewServer(server.Server.Handler)

	t.Cleanup(testServer.Close)

	return httpexpect.Default(t, testServer.URL)
}

func TestHTTPService_CreateLead(t *testing.T) {
	service := &testLeadService{}
	e := newHTTPExpect(t, service)

	resp := e.POST(createLeadPath).
		WithHeader("X-Request-Id", requestID).
		WithJSON(map[string]any{
			"name":    "Sergey",
			"email":   "sergey@example.com",
			"company": "Example",
			"message": "Functional test",
		}).
		Expect().
		Status(http.StatusOK)

	resp.Header("X-Request-Id").IsEqual(requestID)

	resp.JSON().Object().
		Value("leadId").Object().
		Value("value").Object().
		Value("value").String().
		IsEqual(leadID)

	require.Equal(t, 1, service.calls)
}

func TestHTTPService_CreateLeadValidationError(t *testing.T) {
	service := &testLeadService{}
	e := newHTTPExpect(t, service)

	resp := e.POST(createLeadPath).
		WithHeader("X-Request-Id", requestID).
		WithJSON(map[string]any{
			"name":  "Sergey",
			"email": "invalid-email",
		}).
		Expect().
		Status(http.StatusBadRequest)

	resp.Header("X-Request-Id").IsEqual(requestID)

	message := resp.JSON().Object().
		Value("message").String().Raw()

	require.NotEmpty(t, message)
	require.NotEqual(t, "invalid request", message)
	require.Equal(t, 0, service.calls)
}
