//go:build unit

package server_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/http/middleware"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/http/server"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newValidationError(t *testing.T, messages ...string) error {
	t.Helper()

	violations := make([]*validate.Violation, 0, len(messages))

	for _, message := range messages {
		violations = append(violations, &validate.Violation{
			Message: &message,
		})
	}

	st, err := status.New(
		codes.InvalidArgument,
		"validation failed",
	).WithDetails(&validate.Violations{
		Violations: violations,
	})

	if err != nil {
		t.Fatalf("create status details: %v", err)
	}

	return st.Err()
}

func TestExtractValidationMessages(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		want   string
		wantOK bool
	}{
		{
			name:   "single violation",
			err:    newValidationError(t, "invalid Email format"),
			want:   "invalid Email format",
			wantOK: true,
		},
		{
			name: "multiple violations",
			err: newValidationError(
				t,
				"invalid Email format",
				"invalid Phone format",
			),
			want:   "invalid Email format; invalid Phone format",
			wantOK: true,
		},
		{
			name: "trim whitespace",
			err: newValidationError(
				t,
				"  invalid Name  ",
				" invalid Email ",
			),
			want:   "invalid Name; invalid Email",
			wantOK: true,
		},
		{
			name:   "empty violations",
			err:    newValidationError(t),
			want:   "",
			wantOK: false,
		},
		{
			name:   "no details",
			err:    status.Error(codes.InvalidArgument, "invalid request"),
			want:   "",
			wantOK: false,
		},
		{
			name:   "different grpc code",
			err:    status.Error(codes.Internal, "internal error"),
			want:   "",
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := server.ExtractValidationMessages(tt.err)

			if got != tt.want {
				t.Errorf("message: expected %q, got %q", tt.want, got)
			}

			if ok != tt.wantOK {
				t.Errorf("ok: expected %t, got %t", tt.wantOK, ok)
			}
		})
	}
}

func executeErrorHandler(
	t *testing.T,
	err error,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/leads",
		nil,
	)

	rec := httptest.NewRecorder()
	mux := runtime.NewServeMux()

	server.ErrorHandler(
		req.Context(),
		mux,
		&runtime.JSONPb{},
		rec,
		req,
		err,
	)

	return rec
}

func TestErrorHandler(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		wantStatusCode int
		wantMessage    string
		wantDetails    bool
	}{
		{
			name: "validation error with violations",
			err: newValidationError(
				t,
				"invalid Email format",
				"invalid Phone format",
			),
			wantStatusCode: http.StatusBadRequest,
			wantMessage:    "invalid Email format; invalid Phone format",
		},
		{
			name:           "validation error without violations",
			err:            status.Error(codes.InvalidArgument, "original error"),
			wantStatusCode: http.StatusBadRequest,
			wantMessage:    "invalid request",
		},
		{
			name:           "internal error",
			err:            status.Error(codes.Internal, "internal error"),
			wantStatusCode: http.StatusInternalServerError,
			wantMessage:    "internal error",
		},
		{
			name:           "not found",
			err:            status.Error(codes.NotFound, "lead not found"),
			wantStatusCode: http.StatusNotFound,
			wantMessage:    "lead not found",
		},
		{
			name:           "conflict",
			err:            status.Error(codes.AlreadyExists, "lead already exists"),
			wantStatusCode: http.StatusConflict,
			wantMessage:    "lead already exists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := executeErrorHandler(t, tt.err)

			if rec.Code != tt.wantStatusCode {
				t.Fatalf(
					"status code: expected %d, got %d",
					tt.wantStatusCode,
					rec.Code,
				)
			}

			var response struct {
				Code    int               `json:"code"`
				Message string            `json:"message"`
				Details []json.RawMessage `json:"details"`
			}

			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}

			if response.Message != tt.wantMessage {
				t.Errorf(
					"message: expected %q, got %q",
					tt.wantMessage,
					response.Message,
				)
			}

			if tt.name == "validation error with violations" ||
				tt.name == "validation error without violations" {
				if len(response.Details) != 0 {
					t.Errorf("expected empty details, got %v", response.Details)
				}
			}
		})
	}
}

func TestErrorHandler_UsesRequestLogger(t *testing.T) {
	var output bytes.Buffer

	log := slog.New(slog.NewJSONHandler(&output, nil))

	err := newValidationError(t, "invalid Email format")

	handler := middleware.Logger(log)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			server.ErrorHandler(
				r.Context(),
				runtime.NewServeMux(),
				&runtime.JSONPb{},
				w,
				r,
				err,
			)
		},
	))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/leads", nil)
	req.Header.Set("X-Request-Id", "test-request-id")

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	got := output.String()

	for _, expected := range []string{
		"HTTP request validation failed",
		"test-request-id",
		"invalid Email format",
	} {
		if !strings.Contains(got, expected) {
			t.Errorf("expected log to contain %q, got:\n%s", expected, got)
		}
	}
}
