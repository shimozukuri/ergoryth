//go:build unit

package middleware_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/http/middleware"
	"github.com/stretchr/testify/assert"
	"golang.org/x/time/rate"
)

func TestRateLimit(t *testing.T) {
	limiter := rate.NewLimiter(0, 2)

	calls := 0

	handler := middleware.RateLimit(limiter)(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			calls++
			w.WriteHeader(http.StatusOK)
		}),
	)

	expectedStatuses := []int{
		http.StatusOK,
		http.StatusOK,
		http.StatusTooManyRequests,
	}

	for _, expectedStatus := range expectedStatuses {
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/leads",
			nil,
		)

		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, req)

		assert.Equal(t, expectedStatus, recorder.Code)
	}

	assert.Equal(t, 2, calls)
}

func TestRequestID(t *testing.T) {
	tests := []struct {
		name          string
		requestID     string
		wantPreserved bool
	}{
		{
			name:          "generate when missing",
			requestID:     "",
			wantPreserved: false,
		},
		{
			name:          "preserve valid UUID",
			requestID:     uuid.NewString(),
			wantPreserved: true,
		},
		{
			name:          "replace invalid UUID",
			requestID:     "invalid-id",
			wantPreserved: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var receivedID string

			handler := middleware.RequestID()(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					receivedID = r.Header.Get(middleware.RequestIDKey)
				},
			))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set(middleware.RequestIDKey, tt.requestID)

			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if _, err := uuid.Parse(receivedID); err != nil {
				t.Fatalf("expected valid UUID, got %q", receivedID)
			}

			if tt.wantPreserved && receivedID != tt.requestID {
				t.Fatalf("expected %q, got %q", tt.requestID, receivedID)
			}

			if !tt.wantPreserved && receivedID == tt.requestID {
				t.Fatalf("expected a new UUID, got %q", receivedID)
			}

			if got := rec.Header().Get(middleware.RequestIDKey); got != receivedID {
				t.Fatalf("response header: expected %q, got %q", receivedID, got)
			}
		})
	}
}

func TestLogger(t *testing.T) {
	var output bytes.Buffer

	log := slog.New(slog.NewTextHandler(&output, nil))

	handler := middleware.ChainMiddlewares(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
		middleware.Logger(log),
		middleware.Trace(),
	)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/leads", nil)
	req.Header.Set(middleware.RequestIDKey, "test-request-id")

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	got := output.String()

	expected := []string{
		"request_id=test-request-id",
		"method=POST",
		"path=/api/v1/leads",
	}

	for _, field := range expected {
		if !strings.Contains(got, field) {
			t.Errorf("expected log to contain %q, got:\n%s", field, got)
		}
	}
}

func TestTrace(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		writeBody  bool
	}{
		{
			name:       "explicit status code",
			statusCode: http.StatusCreated,
		},
		{
			name:      "default status code",
			writeBody: true,
		},
		{
			name: "empty response",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer

			log := slog.New(slog.NewTextHandler(&output, nil))

			handler := middleware.ChainMiddlewares(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tt.statusCode != 0 {
						w.WriteHeader(tt.statusCode)
					}

					if tt.writeBody {
						_, _ = w.Write([]byte("response"))
					}
				}),
				middleware.Logger(log),
				middleware.Trace(),
			)

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			expectedStatus := tt.statusCode
			if expectedStatus == 0 {
				expectedStatus = http.StatusOK
			}

			got := output.String()

			if !strings.Contains(got, "status_code="+
				http.StatusText(expectedStatus)) &&
				!strings.Contains(got, "status_code="+
					strconv.Itoa(expectedStatus)) {
				t.Errorf("expected status_code=%d, got:\n%s", expectedStatus, got)
			}

			if !strings.Contains(got, "latency=") {
				t.Errorf("expected latency in log, got:\n%s", got)
			}
		})
	}
}

func TestChainMiddlewares(t *testing.T) {
	var calls []string

	first := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, "first: before")

			next.ServeHTTP(w, r)

			calls = append(calls, "first: after")
		})
	}

	second := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, "second: before")

			next.ServeHTTP(w, r)

			calls = append(calls, "second: after")
		})
	}

	handler := middleware.ChainMiddlewares(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, "handler")
		}),
		first,
		second,
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	expected := []string{
		"first: before",
		"second: before",
		"handler",
		"second: after",
		"first: after",
	}

	if !reflect.DeepEqual(calls, expected) {
		t.Fatalf("expected %v, got %v", expected, calls)
	}
}
