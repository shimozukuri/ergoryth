package interceptor

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	internallogger "github.com/shimozukuri/ergoryth/backend/internal/infrastructure/logger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const requestIDKey = "X-Request-Id"

func Logging(log *slog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		var requestID string

		if md, ok := metadata.FromIncomingContext(ctx); ok {
			values := md.Get(requestIDKey)

			if len(values) > 0 {
				requestID = values[0]
			}
		}

		if _, err := uuid.Parse(requestID); err != nil {
			requestID = uuid.NewString()
		}

		requestLogger := log.With(
			slog.String("request_id", requestID),
			slog.String("method", info.FullMethod),
		)

		ctx = internallogger.ToContext(ctx, requestLogger)

		start := time.Now()

		resp, err := handler(ctx, req)

		code := status.Code(err)
		st := status.Convert(err)

		attrs := []slog.Attr{
			slog.String("grpc_code", st.Code().String()),
			slog.Duration("duration", time.Since(start)),
		}

		if message := st.Message(); message != "" {
			attrs = append(
				attrs,
				slog.String("grpc_message", message),
			)
		}

		switch code {
		case codes.OK:
			requestLogger.LogAttrs(
				ctx,
				slog.LevelInfo,
				"gRPC request completed",
				attrs...,
			)

		case codes.Canceled, codes.NotFound:
			requestLogger.LogAttrs(
				ctx,
				slog.LevelDebug,
				"gRPC request completed",
				attrs...,
			)

		case codes.InvalidArgument,
			codes.AlreadyExists,
			codes.Aborted,
			codes.FailedPrecondition,
			codes.PermissionDenied,
			codes.Unauthenticated,
			codes.ResourceExhausted,
			codes.DeadlineExceeded:

			requestLogger.LogAttrs(
				ctx,
				slog.LevelWarn,
				"gRPC request completed",
				attrs...,
			)

		default:
			requestLogger.LogAttrs(
				ctx,
				slog.LevelError,
				"gRPC request completed",
				attrs...,
			)
		}

		return resp, err
	}
}
