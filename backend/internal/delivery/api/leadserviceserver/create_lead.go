package leadserviceserver

import (
	"context"
	"errors"
	"log/slog"

	"github.com/shimozukuri/ergoryth/backend/internal/application/service/lead/command/createlead"
	internalerrors "github.com/shimozukuri/ergoryth/backend/internal/errors"
	commonleadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/common/leads/v1"
	commonv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/common/v1"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (i *Implementation) CreateLead(
	ctx context.Context,
	req *leadsv1.CreateLeadRequest,
) (*leadsv1.CreateLeadResponse, error) {
	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"request is required",
		)
	}

	cmd := createlead.Command{
		Name:    req.GetName(),
		Company: req.GetCompany(),
		Email:   req.Email,
		Phone:   req.Phone,
		Message: req.GetMessage(),
	}

	id, err := i.createLeadHandler.Handle(ctx, cmd)
	if err != nil {
		return nil, mapCreateLeadError(ctx, err)
	}

	return &leadsv1.CreateLeadResponse{
		LeadId: &commonleadsv1.ID{
			Value: &commonv1.UUID{
				Value: id.String(),
			},
		},
	}, nil
}

func mapCreateLeadError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")

	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")

	case errors.Is(err, internalerrors.ErrInvalidArgument):
		return status.Error(codes.InvalidArgument, "invalid lead data")

	default:
		slog.ErrorContext(
			ctx,
			"failed to create lead",
			"error",
			err,
		)

		return status.Error(codes.Internal, "internal server error")
	}
}
