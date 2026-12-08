// Package user assembles the User bounded context.
package user

import (
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/event/outbox/publish"
	"github.com/go-jimu/components/message"
	"github.com/go-jimu/template/gen/user/private/v1/userv1connect"
	"github.com/go-jimu/template/gen/user/public/v1/userpublicv1connect"
	"github.com/go-jimu/template/internal/business/user/application"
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
		application.NewApplication,
		query.NewUsers,
		userconnectrpc.NewHandler,
		userconnectrpc.NewProfileHandler,
	),
	// The Integration Messages the User context publishes, one line each:
	// publish.Bind registers the Domain Event type on the Outbox and runs the
	// translation under the handler name until the message is published.
	fx.Invoke(func(relay *outbox.Outbox, publisher message.Publisher) error {
		return publish.Bind(relay, publication.UserRegisteredHandler, publisher, publication.UserRegistered)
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
