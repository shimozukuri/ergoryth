package logger

import (
	"context"
	"log/slog"
)

type loggerContextKey struct{}

func ToContext(
	ctx context.Context,
	log *slog.Logger,
) context.Context {
	if log == nil {
		log = slog.Default()
	}

	return context.WithValue(ctx, loggerContextKey{}, log)
}

func FromContext(ctx context.Context) *slog.Logger {
	if ctx != nil {
		if log, ok := ctx.Value(loggerContextKey{}).(*slog.Logger); ok && log != nil {
			return log
		}
	}

	return slog.Default()
}
