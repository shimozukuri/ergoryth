package email

import (
	"fmt"

	"github.com/shimozukuri/ergoryth/backend/internal/application/outbox"
)

func buildMessage(n outbox.Notification) string {
	return fmt.Sprintf(
		"Новая заявка\n\n"+
			"ID заявки: %s\n"+
			"Имя: %s\n"+
			"Компания: %s\n"+
			"Email: %s\n"+
			"Номер телефона: %s\n"+
			"Сообщение: %s\n",
		n.LeadID.String(),
		n.Name,
		n.Company,
		stringValue(n.Email),
		stringValue(n.Phone),
		n.Message,
	)
}

func stringValue(value *string) string {
	if value == nil {
		return "-"
	}

	return *value
}
