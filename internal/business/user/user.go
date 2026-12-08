// Package user assembles the User bounded context.
package user

import (
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/template/gen/user/private/v1/userv1connect"
	"github.com/go-jimu/template/gen/user/public/v1/userpublicv1connect"
	"github.com/go-jimu/template/internal/business/user/application"
	"github.com/go-jimu/template/internal/business/user/application/eventhandler"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/infrastructure"
	"github.com/go-jimu/template/internal/business/user/infrastructure/publication"
	userconnectrpc "github.com/go-jimu/template/internal/business/user/transport/connectrpc"
	sharedconnectrpc "github.com/go-jimu/template/internal/pkg/connectrpc"
	"go.uber.org/fx"
)

// Module wires User Domain, Application, Transport, and Infrastructure objects.
var Module = fx.Module(
	"business.user",
	fx.Provide(
		infrastructure.NewUserRepository,
		infrastructure.NewUserQueryRepository,
		infrastructure.NewRegistrationCounter,
		eventhandler.NewRegistrationCountHandler,
		application.NewApplication,
		query.NewUsers,
		userconnectrpc.NewHandler,
		userconnectrpc.NewProfileHandler,
	),
	// Bind each must-run Domain Event Handler to the Outbox: Bind registers
	// its event type and subscribes it under the handler's Name.
	fx.Invoke(func(relay *outbox.Outbox, counts *eventhandler.RegistrationCountHandler) error {
		return outbox.Bind(relay, counts.Name(), counts.Handle)
	}),
	// Publish the context's Integration Messages through the Outbox.
	fx.Invoke(publication.Bind),
	fx.Invoke(func(
		handler userv1connect.UserServiceHandler,
		profiles userpublicv1connect.ProfileServiceHandler,
		server sharedconnectrpc.Server,
	) {
		userv1connect.RegisterUserServiceHandler(server.Registry(), handler)
		userpublicv1connect.RegisterProfileServiceHandler(server.Registry(), profiles)
	}),
)
