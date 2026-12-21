package outbox

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	appoutbox "github.com/shimozukuri/ergoryth/backend/internal/application/outbox"
)

const claimBatchQuery = `
	WITH candidates AS (
		SELECT o.id, o.lead_id
		FROM ergoryth.email_outbox AS o
		WHERE o.status = $1
			AND o.available_at <= NOW()
		ORDER BY o.created_at, o.id
		LIMIT $2
		FOR UPDATE OF o SKIP LOCKED
	)
	UPDATE ergoryth.email_outbox AS o
	SET available_at = NOW() +
    	make_interval(secs => $3::double precision / 1000)
	FROM candidates AS c
	JOIN ergoryth.leads AS l ON l.id = c.lead_id
	WHERE o.id = c.id
	RETURNING
		o.id,
		o.lead_id,
		l.name,
		l.email,
		l.phone,
		l.company,
		l.message,
		o.attempts
`

const markSentQuery = `
	UPDATE ergoryth.email_outbox
	SET
		status = $2,
		sent_at = NOW(),
		last_error = NULL
	WHERE id = $1
		AND status = $3
`

const markFailedQuery = `
	UPDATE ergoryth.email_outbox
	SET
		attempts = attempts + 1,
		last_error = $2,
		status = CASE
			WHEN attempts + 1 >= $5 THEN $4
			ELSE $6
		END,
		available_at = CASE
			WHEN attempts + 1 >= $5 THEN available_at
			ELSE $3
		END
	WHERE id = $1
		AND status = $6
`

func (r *Repository) ClaimBatch(
	ctx context.Context,
	limit int16,
	lease time.Duration,
) ([]appoutbox.Notification, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("limit must be positive")
	}

	if lease <= 0 || lease.Milliseconds() <= 0 {
		return nil, fmt.Errorf("lease must be at least one millisecond")
	}

	ctx, cancel := context.WithTimeout(ctx, r.executor.OpTimeout())
	defer cancel()

	rows, err := r.executor.Query(
		ctx,
		claimBatchQuery,
		appoutbox.StatusPending.String(),
		limit,
		lease.Milliseconds(),
	)
	if err != nil {
		return nil, fmt.Errorf("query outbox messages: %w", err)
	}
	defer rows.Close()

	messages := make(
		[]appoutbox.Notification,
		0,
		limit,
	)

	for rows.Next() {
		var (
			message  appoutbox.Notification
			outboxID string
			leadID   string
			email    pgtype.Text
			phone    pgtype.Text
		)

		if err := rows.Scan(
			&outboxID,
			&leadID,
			&message.Name,
			&email,
			&phone,
			&message.Company,
			&message.Message,
			&message.Attempts,
		); err != nil {
			return nil, fmt.Errorf("scan outbox message: %w", err)
		}

		message.ID, err = uuid.Parse(outboxID)
		if err != nil {
			return nil, fmt.Errorf("parse outbox ID: %w", err)
		}

		message.LeadID, err = uuid.Parse(leadID)
		if err != nil {
			return nil, fmt.Errorf("parse lead ID: %w", err)
		}

		if email.Valid {
			message.Email = &email.String
		}

		if phone.Valid {
			message.Phone = &phone.String
		}

		messages = append(messages, message)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate outbox messages: %w", err)
	}

	return messages, nil
}

func (r *Repository) MarkSent(
	ctx context.Context,
	id uuid.UUID,
) error {
	ctx, cancel := context.WithTimeout(ctx, r.executor.OpTimeout())
	defer cancel()

	tag, err := r.executor.Exec(
		ctx,
		markSentQuery,
		id.String(),
		appoutbox.StatusSent.String(),
		appoutbox.StatusPending.String(),
	)
	if err != nil {
		return fmt.Errorf("mark outbox message sent: %w", err)
	}

	if tag.RowsAffected() != 1 {
		return fmt.Errorf("outbox message %s is not pending", id)
	}

	return nil
}

func (r *Repository) MarkFailed(
	ctx context.Context,
	id uuid.UUID,
	cause error,
	retryAt time.Time,
	maxAttempts int16,
) error {
	if cause == nil {
		return fmt.Errorf("failure cause is required")
	}

	if maxAttempts <= 0 {
		return fmt.Errorf("max attempts must be positive")
	}

	ctx, cancel := context.WithTimeout(ctx, r.executor.OpTimeout())
	defer cancel()

	tag, err := r.executor.Exec(
		ctx,
		markFailedQuery,
		id.String(),
		cause.Error(),
		retryAt.UTC(),
		appoutbox.StatusFailed.String(),
		maxAttempts,
		appoutbox.StatusPending.String(),
	)
	if err != nil {
		return fmt.Errorf("mark outbox message failed: %w", err)
	}

	if tag.RowsAffected() != 1 {
		return fmt.Errorf("outbox message %s is not pending", id)
	}

	return nil
}

var _ appoutbox.DeliveryRepository = (*Repository)(nil)
