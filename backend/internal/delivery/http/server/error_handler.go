package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/shimozukuri/ergoryth/backend/internal/infrastructure/logger"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func ErrorHandler(
	ctx context.Context,
	mux *runtime.ServeMux,
	marshaler runtime.Marshaler,
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	log := logger.FromContext(ctx)
	st := status.Convert(err)

	switch st.Code() {
	case codes.InvalidArgument:
		message, ok := ExtractValidationMessages(err)

		if !ok {
			message = "invalid request"
		}

		log.Warn(
			"HTTP request validation failed",
			slog.String("message", message),
		)

		err = status.Error(codes.InvalidArgument, message)

	default:
		log.Error(
			"HTTP request failed",
			slog.String("grpc_code", st.Code().String()),
			slog.Any("error", err),
		)
	}

	runtime.DefaultHTTPErrorHandler(
		ctx,
		mux,
		marshaler,
		w,
		r,
		err,
	)
}

func ExtractValidationMessages(err error) (string, bool) {
	st := status.Convert(err)

	if st.Code() != codes.InvalidArgument {
		return "", false
	}

	for _, detail := range st.Details() {
		violations, ok := detail.(*validate.Violations)
		if !ok {
			continue
		}

		messages := make([]string, 0, len(violations.GetViolations()))

		for _, violation := range violations.GetViolations() {
			message := strings.TrimSpace(violation.GetMessage())

			if message != "" {
				messages = append(messages, message)
			}
		}

		if len(messages) > 0 {
			return strings.Join(messages, "; "), true
		}
	}

	return "", false
}
