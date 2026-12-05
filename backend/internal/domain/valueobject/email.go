package valueobject

import (
	"fmt"
	"regexp"
	"strings"

	internalerrors "github.com/shimozukuri/ergoryth/backend/internal/errors"
)

type Email struct {
	value string
}

func NewEmail(value string) (Email, error) {
	email := strings.TrimSpace(value)

	if err := validateEmail(email); err != nil {
		return Email{}, fmt.Errorf(
			"validate email value: %w",
			err,
		)
	}

	return Email{value: email}, nil
}

func validateEmail(value string) error {
	if value == "" {
		return fmt.Errorf(
			"'Email' must not be empty: %w'",
			internalerrors.ErrInvalidArgument,
		)
	}

	re := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+[.][a-zA-Z]{2,}$`)

	if len(value) > 254 || !re.MatchString(value) {
		return fmt.Errorf(
			"invalid 'Email' format: %w': %s",
			internalerrors.ErrInvalidArgument,
			value,
		)
	}

	return nil
}

func (e Email) String() string {
	return e.value
}
