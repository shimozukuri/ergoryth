package outbox

import "github.com/google/uuid"

type Notification struct {
	ID       uuid.UUID
	LeadID   uuid.UUID
	Name     string
	Email    *string
	Phone    *string
	Company  string
	Message  string
	Attempts int
}
