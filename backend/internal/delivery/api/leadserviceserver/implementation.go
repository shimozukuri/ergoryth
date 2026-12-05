package leadserviceserver

import (
	"context"

	"github.com/shimozukuri/ergoryth/backend/internal/application/service/lead/command/createlead"
	"github.com/shimozukuri/ergoryth/backend/internal/domain/entity/lead"
	leadsv1 "github.com/shimozukuri/ergoryth/backend/internal/generated/pb/ergoryth/leads/v1"
)

//go:generate go run github.com/vektra/mockery/v2@v2.53.8 --name=CreateLeadHandler
type CreateLeadHandler interface {
	Handle(
		ctx context.Context,
		cmd createlead.Command,
	) (lead.ID, error)
}

type Implementation struct {
	leadsv1.UnimplementedLeadServiceServer

	createLeadHandler CreateLeadHandler
}

func NewImplementation(
	createLeadHandler CreateLeadHandler,
) *Implementation {
	return &Implementation{
		createLeadHandler: createLeadHandler,
	}
}
