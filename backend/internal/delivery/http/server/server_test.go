//go:build integration

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shimozukuri/ergoryth/backend/internal/application/service/lead/command/createlead"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver/mocks"
	httpserver "github.com/shimozukuri/ergoryth/backend/internal/delivery/http/server"
	"github.com/shimozukuri/ergoryth/backend/internal/domain/entity/lead"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
)

func strPtr(value string) *string {
	return &value
}

func newTestHTTPServer(
	t *testing.T,
	service leadsv1.LeadServiceServer,
) *httptest.Server {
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
		15*time.Second,
		60*time.Second,
		service,
	)
	require.NoError(t, err)

	testServer := httptest.NewServer(server.Server.Handler)

	t.Cleanup(func() {
		testServer.Close()
	})

	return testServer
}

func TestServer_CreateLead_Success(t *testing.T) {
	name := "John Doe"
	company := "Example"
	email := "john@example.com"
	phone := "71234567890"
	message := "Hello World"

	var id lead.ID

	command := createlead.Command{
		Name:    name,
		Company: company,
		Email:   strPtr(email),
		Phone:   strPtr(phone),
		Message: message,
	}

	handler := mocks.NewCreateLeadHandler(t)

	handler.
		On("Handle", mock.Anything, command).
		Return(id, nil).
		Once()

	implementation := leadserviceserver.NewImplementation(handler)

	server := newTestHTTPServer(t, implementation)

	body := `{
        "name": "John Doe",
        "company": "Example",
        "email": "john@example.com",
        "phone": "71234567890",
        "message": "Hello World"
    }`

	resp, err := http.Post(
		server.URL+"/api/v1/leads",
		"application/json",
		strings.NewReader(body),
	)

	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	responseBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var response leadsv1.CreateLeadResponse

	err = protojson.Unmarshal(responseBody, &response)
	require.NoError(t, err)

	require.NotNil(t, response.GetLeadId())
	require.NotNil(t, response.GetLeadId().GetValue())

	require.Equal(
		t,
		id.String(),
		response.GetLeadId().GetValue().GetValue(),
	)
}

func TestServer_CreateLead_Validation(t *testing.T) {
	tests := []struct {
		name string
		body map[string]any
	}{
		{
			name: "name too short",
			body: map[string]any{
				"name":  "J",
				"email": "john@example.com",
			},
		},
		{
			name: "name contains invalid characters",
			body: map[string]any{
				"name":  "John123",
				"email": "john@example.com",
			},
		},
		{
			name: "invalid email",
			body: map[string]any{
				"name":  "John Doe",
				"email": "invalid-email",
			},
		},
		{
			name: "invalid phone",
			body: map[string]any{
				"name":  "John Doe",
				"phone": "123",
			},
		},
		{
			name: "contacts are empty",
			body: map[string]any{
				"name": "John Doe",
			},
		},
		{
			name: "company too long",
			body: map[string]any{
				"name":    "John Doe",
				"email":   "john@example.com",
				"company": strings.Repeat("a", 151),
			},
		},
		{
			name: "message too long",
			body: map[string]any{
				"name":    "John Doe",
				"email":   "john@example.com",
				"message": strings.Repeat("a", 2001),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := mocks.NewCreateLeadHandler(t)

			implementation := leadserviceserver.NewImplementation(
				handler,
			)

			server := newTestHTTPServer(t, implementation)

			body, err := json.Marshal(tt.body)
			require.NoError(t, err)

			resp, err := http.Post(
				server.URL+"/api/v1/leads",
				"application/json",
				bytes.NewReader(body),
			)

			var response struct {
				Code    int               `json:"code"`
				Message string            `json:"message"`
				Details []json.RawMessage `json:"details"`
			}

			err = json.NewDecoder(resp.Body).Decode(&response)

			require.NoError(t, err)
			require.Equal(t, 3, response.Code)
			require.NotEmpty(t, response.Message)
			require.Empty(t, response.Details)

			require.NoError(t, err)
			defer resp.Body.Close()

			require.Equal(
				t,
				http.StatusBadRequest,
				resp.StatusCode,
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

func TestServer_CreateLead_HandlerError(t *testing.T) {
	handler := mocks.NewCreateLeadHandler(t)

	handler.
		On("Handle", mock.Anything, mock.Anything).
		Return(lead.ID{}, errors.New("database unavailable")).
		Once()

	implementation := leadserviceserver.NewImplementation(handler)

	server := newTestHTTPServer(t, implementation)

	body := `{
        "name": "John Doe",
        "email": "john@example.com"
    }`

	resp, err := http.Post(
		server.URL+"/api/v1/leads",
		"application/json",
		strings.NewReader(body),
	)

	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}

func TestServer_CreateLead_InvalidJSON(t *testing.T) {
	handler := mocks.NewCreateLeadHandler(t)

	implementation := leadserviceserver.NewImplementation(handler)
	server := newTestHTTPServer(t, implementation)

	resp, err := http.Post(
		server.URL+"/api/v1/leads",
		"application/json",
		strings.NewReader(`{"name":`),
	)

	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)

	handler.AssertNotCalled(
		t,
		"Handle",
		mock.Anything,
		mock.Anything,
	)
}

func TestServer_CreateLead_MethodNotAllowed(t *testing.T) {
	handler := mocks.NewCreateLeadHandler(t)

	implementation := leadserviceserver.NewImplementation(handler)
	server := newTestHTTPServer(t, implementation)

	resp, err := http.Get(server.URL + "/api/v1/leads")

	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusNotImplemented, resp.StatusCode)

	handler.AssertNotCalled(
		t,
		"Handle",
		mock.Anything,
		mock.Anything,
	)
}

func TestServer_HealthChecks(t *testing.T) {
	tests := []struct {
		name           string
		path           string
		pingErr        error
		expectedStatus int
		expectedCalls  int
	}{
		{
			name:           "liveness",
			path:           "/healthz",
			pingErr:        errors.New("postgres unavailable"),
			expectedStatus: http.StatusOK,
			expectedCalls:  0,
		},
		{
			name:           "readiness success",
			path:           "/readyz",
			expectedStatus: http.StatusOK,
			expectedCalls:  1,
		},
		{
			name:           "readiness unavailable",
			path:           "/readyz",
			pingErr:        errors.New("postgres unavailable"),
			expectedStatus: http.StatusServiceUnavailable,
			expectedCalls:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := slog.New(
				slog.NewTextHandler(io.Discard, nil),
			)

			calls := 0

			ping := func(_ context.Context) error {
				calls++
				return tt.pingErr
			}

			srv, err := httpserver.New(
				log,
				ping,
				0,
				time.Second,
				time.Second,
				time.Second,
				time.Second,
				&leadsv1.UnimplementedLeadServiceServer{},
			)
			require.NoError(t, err)

			req := httptest.NewRequest(
				http.MethodGet,
				tt.path,
				nil,
			)

			recorder := httptest.NewRecorder()

			srv.Server.Handler.ServeHTTP(recorder, req)

			assert.Equal(t, tt.expectedStatus, recorder.Code)
			assert.Equal(t, tt.expectedCalls, calls)
		})
	}
}
