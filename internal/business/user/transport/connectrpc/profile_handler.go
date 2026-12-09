package connectrpc

import (
	"context"

	userpublicv1 "github.com/go-jimu/template/gen/user/public/v1"
	"github.com/go-jimu/template/gen/user/public/v1/userpublicv1connect"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/samber/oops"
)

// ProfileHandler serves the public ProfileService contract to web and app
// clients through the same query.Users as UserService.
type ProfileHandler struct {
	users *query.Users
}

var _ userpublicv1connect.ProfileServiceHandler = (*ProfileHandler)(nil)

// NewProfileHandler creates the ProfileService RPC Handler.
func NewProfileHandler(users *query.Users) userpublicv1connect.ProfileServiceHandler {
	return &ProfileHandler{users: users}
}

// GetProfile maps the protocol request to the Users.Get query.
func (h *ProfileHandler) GetProfile(
	ctx context.Context,
	request *userpublicv1.GetProfileRequest,
) (*userpublicv1.GetProfileResponse, error) {
	if request.GetId() == "" {
		return nil, invalidArgument(oops.With("field", "id").New("id is required"))
	}
	result, err := h.users.Get(ctx, request.GetId())
	if err != nil {
		return nil, mapError(err)
	}
	return &userpublicv1.GetProfileResponse{
		Profile: readUserToProfile(result),
	}, nil
}
