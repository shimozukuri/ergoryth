package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/shimozukuri/ergoryth/backend/internal/application/outbox"
)

type Worker struct {
	log        *slog.Logger
	repository outbox.DeliveryRepository
	sender     outbox.Sender
	config     Config
}

func NewWorker(
	log *slog.Logger,
	repository outbox.DeliveryRepository,
	sender outbox.Sender,
	config Config,
) (*Worker, error) {
	if log == nil {
		return nil, fmt.Errorf("logger is required")
	}

	if repository == nil {
		return nil, fmt.Errorf("outbox repository is required")
	}

	if sender == nil {
		return nil, fmt.Errorf("notification sender is required")
	}

	if config.BatchSize <= 0 {
		return nil, fmt.Errorf("batch size must be positive")
	}

	if config.PollInterval <= 0 ||
		config.Lease <= 0 ||
		config.SendTimeout <= 0 {
		return nil, fmt.Errorf("worker timeouts must be positive")
	}

	if config.MaxAttempts <= 0 {
		return nil, fmt.Errorf("max attempts must be positive")
	}

	if config.RetryBaseDelay <= 0 ||
		config.RetryMaxDelay < config.RetryBaseDelay {
		return nil, fmt.Errorf("invalid retry delays")
	}

	minimumLease := config.SendTimeout * time.Duration(config.BatchSize)
	if config.Lease <= minimumLease {
		return nil, fmt.Errorf("lease must exceed maximum batch processing time")
	}

	return &Worker{
		log:        log.With(slog.String("component", "outbox_worker")),
		repository: repository,
		sender:     sender,
		config:     config,
	}, nil
}

func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.config.PollInterval)
	defer ticker.Stop()

	w.log.Info("outbox worker started")

	defer w.log.Info("outbox worker stopped")

	for {
		if err := w.processBatch(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}

			w.log.ErrorContext(
				ctx,
				"process outbox batch",
				slog.Any("error", err),
			)
		}

		select {
		case <-ctx.Done():
			return nil

		case <-ticker.C:
		}
	}
}

func (w *Worker) processBatch(ctx context.Context) error {
	notifications, err := w.repository.ClaimBatch(
		ctx,
		w.config.BatchSize,
		w.config.Lease,
	)
	if err != nil {
		return fmt.Errorf("claim outbox messages: %w", err)
	}

	for _, notification := range notifications {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		w.processNotification(ctx, notification)
	}

	return nil
}

func (w *Worker) processNotification(
	ctx context.Context,
	notification outbox.Notification,
) {
	sendCtx, cancel := context.WithTimeout(
		ctx,
		w.config.SendTimeout,
	)

	err := w.sender.Send(sendCtx, notification)
	cancel()

	if err != nil {
		retryAt := time.Now().UTC().Add(
			w.retryDelay(notification.Attempts + 1),
		)

		if markErr := w.repository.MarkFailed(
			ctx,
			notification.ID,
			err,
			retryAt,
			w.config.MaxAttempts,
		); markErr != nil {
			w.log.ErrorContext(
				ctx,
				"mark outbox message failed",
				slog.String("outbox_id", notification.ID.String()),
				slog.Any("send_error", err),
				slog.Any("error", markErr),
			)

			return
		}

		w.log.WarnContext(
			ctx,
			"outbox message delivery failed",
			slog.String("outbox_id", notification.ID.String()),
			slog.Int("attempt", notification.Attempts+1),
			slog.Any("error", err),
		)

		return
	}

	if err := w.repository.MarkSent(ctx, notification.ID); err != nil {
		w.log.ErrorContext(
			ctx,
			"mark outbox message sent",
			slog.String("outbox_id", notification.ID.String()),
			slog.Any("error", err),
		)

		return
	}

	w.log.InfoContext(
		ctx,
		"outbox message delivered",
		slog.String("outbox_id", notification.ID.String()),
	)
}

func (w *Worker) retryDelay(attempt int) time.Duration {
	delay := w.config.RetryBaseDelay

	for i := 1; i < attempt && delay < w.config.RetryMaxDelay; i++ {
		if delay > w.config.RetryMaxDelay/2 {
			return w.config.RetryMaxDelay
		}

		delay *= 2
	}

	if delay > w.config.RetryMaxDelay {
		return w.config.RetryMaxDelay
	}

	return delay
}
