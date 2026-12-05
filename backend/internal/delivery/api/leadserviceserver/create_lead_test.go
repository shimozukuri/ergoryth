//go:build unit

package leadserviceserver_test

import (
	"context"
	"errors"
	"testing"

	"github.com/shimozukuri/ergoryth/backend/internal/application/service/lead/command/createlead"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver"
	"github.com/shimozukuri/ergoryth/backend/internal/delivery/api/leadserviceserver/mocks"
	"github.com/shimozukuri/ergoryth/backend/internal/domain/entity/lead"
	internalerrors "github.com/shimozukuri/ergoryth/backend/internal/errors"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func strPtr(value string) *string {
	return &value
}

func TestImplementation_CreateLead_Success(t *testing.T) {
	name := "John Doe"
	company := "Example"
	email := "test@example.com"
	phone := "71234567890"
	message := "Hello World"

	var id lead.ID

	command := createlead.Command{
		Name:    name,
		Company: company,
		Email:   strPtr(email),
		Phone:   strPtr(phone),
		Message: message,
	}

	handler := mocks.NewCreateLeadHandler(t)

	handler.
		On("Handle", mock.Anything, command).
		Return(id, nil).
		Once()

	implementation := leadserviceserver.NewImplementation(handler)

	req := &leadsv1.CreateLeadRequest{
		Name:    name,
		Company: strPtr(company),
		Email:   strPtr(email),
		Phone:   strPtr(phone),
		Message: strPtr(message),
	}

	resp, err := implementation.CreateLead(context.Background(), req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.GetLeadId())
	require.NotNil(t, resp.GetLeadId().GetValue())

	assert.Equal(t, id.String(), resp.GetLeadId().GetValue().GetValue())
}

func TestImplementation_CreateLead_NilRequest(t *testing.T) {
	handler := mocks.NewCreateLeadHandler(t)

	implementation := leadserviceserver.NewImplementation(handler)

	resp, err := implementation.CreateLead(context.Background(), nil)

	require.Error(t, err)
	require.Nil(t, resp)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	handler.AssertNotCalled(t, "Handle", mock.Anything, mock.Anything)
}

func TestImplementation_CreateLead_HandleError(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		expectedCode codes.Code
	}{
		{
			name:         "invalid argument",
			err:          internalerrors.ErrInvalidArgument,
			expectedCode: codes.InvalidArgument,
		},
		{
			name:         "context canceled",
			err:          context.Canceled,
			expectedCode: codes.Canceled,
		},
		{
			name:         "context deadline exceeded",
			err:          context.DeadlineExceeded,
			expectedCode: codes.DeadlineExceeded,
		},
		{
			name:         "internal error",
			err:          errors.New("internal error"),
			expectedCode: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := mocks.NewCreateLeadHandler(t)

			handler.
				On("Handle", mock.Anything, mock.Anything).
				Return(lead.ID{}, tt.err).
				Once()

			implementation := leadserviceserver.NewImplementation(handler)

			req := &leadsv1.CreateLeadRequest{
				Name: "John Doe",
			}

			resp, err := implementation.CreateLead(context.Background(), req)

			require.Nil(t, resp)
			require.Error(t, err)

			assert.Equal(t, tt.expectedCode, status.Code(err))
		})
	}
}
