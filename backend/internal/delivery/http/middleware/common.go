package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/http/response"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/logger"
	"golang.org/x/time/rate"
)

var (
	RequestIDKey = "X-Request-Id"
)

func RateLimit(limiter *rate.Limiter) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if !limiter.Allow() {
				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				w.WriteHeader(http.StatusTooManyRequests)

				_, _ = w.Write([]byte(
					`{"code":8,"message":"too many requests"}`,
				))

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func RequestID() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := r.Header.Get(RequestIDKey)
			if _, err := uuid.Parse(requestID); err != nil {
				requestID = uuid.NewString()
			}

			r.Header.Set(RequestIDKey, requestID)
			w.Header().Set(RequestIDKey, requestID)

			next.ServeHTTP(w, r)
		})
	}
}

func Logger(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := r.Header.Get(RequestIDKey)

			l := log.With(
				slog.String("request_id", requestID),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
			)

			ctx := logger.ToContext(r.Context(), l)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func Trace() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log := logger.FromContext(r.Context())
			rw := &response.Writer{ResponseWriter: w}

			before := time.Now()

			next.ServeHTTP(rw, r)

			statusCode := rw.GetStatusCode()

			log.Info(
				"HTTP request completed",
				slog.Int("status_code", statusCode),
				slog.Duration("latency", time.Now().Sub(before)),
			)
		})
	}
}
