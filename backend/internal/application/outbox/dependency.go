package outbox

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type DeliveryRepository interface {
	ClaimBatch(
		ctx context.Context,
		limit int16,
		lease time.Duration,
	) ([]Notification, error)

	MarkSent(
		ctx context.Context,
		id uuid.UUID,
	) error

	MarkFailed(
		ctx context.Context,
		id uuid.UUID,
		err error,
		retryAt time.Time,
		maxAttempts int16,
	) error
}

type Sender interface {
	Send(
		ctx context.Context,
		notification Notification,
	) error
}
