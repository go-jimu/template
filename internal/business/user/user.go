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
		eventhandler.NewUserCreatedHandler,
		application.NewApplication,
		query.NewUsers,
		userconnectrpc.NewHandler,
		userconnectrpc.NewProfileHandler,
	),
	// Bind each must-run handler to the Outbox: Bind registers its Domain
	// Event type and subscribes it under the handler's Name.
	fx.Invoke(func(
		relay *outbox.Outbox,
		handler *eventhandler.UserCreatedHandler,
	) error {
		return outbox.Bind(relay, handler.Name(), handler.Handle)
	}),
	fx.Invoke(func(
		handler userv1connect.UserServiceHandler,
		profiles userpublicv1connect.ProfileServiceHandler,
		server sharedconnectrpc.Server,
	) {
		userv1connect.RegisterUserServiceHandler(server.Registry(), handler)
		userpublicv1connect.RegisterProfileServiceHandler(server.Registry(), profiles)
	}),
)
