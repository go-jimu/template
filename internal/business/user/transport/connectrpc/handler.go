// Package connectrpc adapts the User context's RPC contracts, the private
// UserService and the public ProfileService. An RPC Handler validates the
// request, delegates once (writes to the Application, reads to query.Users),
// and translates errors to Connect codes with mapError.
package connectrpc

import (
	"context"

	userv1 "github.com/go-jimu/template/gen/user/private/v1"
	"github.com/go-jimu/template/gen/user/private/v1/userv1connect"
	"github.com/go-jimu/template/internal/business/user/application"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/google/uuid"
	"github.com/samber/oops"
)

// Handler serves the private UserService contract.
type Handler struct {
	application *application.Application
	users       *query.Users
}

var _ userv1connect.UserServiceHandler = (*Handler)(nil)

// NewHandler creates the UserService RPC Handler.
func NewHandler(app *application.Application, users *query.Users) userv1connect.UserServiceHandler {
	return &Handler{application: app, users: users}
}

// Create maps the request to CreateUser, rejecting a request_id that is not a non-nil UUID and passing its canonical form, so one UUID in two spellings is one request.
func (h *Handler) Create(
	ctx context.Context,
	request *userv1.CreateRequest,
) (*userv1.CreateResponse, error) {
	requestID, err := uuid.Parse(request.GetRequestId())
	if err != nil || requestID == uuid.Nil {
		return nil, invalidArgument(oops.With("field", "request_id").New("request_id must be a UUID"))
	}
	result, err := h.application.CreateUser(ctx, application.CreateUser{
		RequestID: requestID.String(),
		Name:      request.GetName(),
		Password:  request.GetPassword(),
		Email:     request.GetEmail(),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &userv1.CreateResponse{
		User: userToProto(result),
	}, nil
}

// Get maps the protocol request to the Users.Get query, rejecting an id that is not a UUID.
func (h *Handler) Get(
	ctx context.Context,
	request *userv1.GetRequest,
) (*userv1.GetResponse, error) {
	userID, err := parseUserID("id", request.GetId())
	if err != nil {
		return nil, invalidArgument(err)
	}
	result, err := h.users.Get(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	return &userv1.GetResponse{
		User: readUserToProto(result),
	}, nil
}

// ChangePassword maps the protocol request to the ChangePassword command, rejecting an id that is not a UUID.
func (h *Handler) ChangePassword(
	ctx context.Context,
	request *userv1.ChangePasswordRequest,
) (*userv1.ChangePasswordResponse, error) {
	userID, err := parseUserID("id", request.GetId())
	if err != nil {
		return nil, invalidArgument(err)
	}
	err = h.application.ChangePassword(ctx, application.ChangePassword{
		UserID:          userID,
		CurrentPassword: request.GetCurrentPassword(),
		NewPassword:     request.GetNewPassword(),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &userv1.ChangePasswordResponse{}, nil
}

// List maps the protocol request to the ListUsers query, rejecting a page_token it did not issue.
func (h *Handler) List(
	ctx context.Context,
	request *userv1.ListRequest,
) (*userv1.ListResponse, error) {
	if request.GetPageSize() < 0 {
		return nil, invalidArgument(oops.With("page_size", request.GetPageSize()).New("page_size cannot be negative"))
	}
	after, err := decodePageToken(request.GetPageToken())
	if err != nil {
		return nil, invalidArgument(err)
	}
	result, err := h.users.List(ctx, query.ListUsers{
		NamePrefix: request.GetNamePrefix(),
		PageSize:   int(request.GetPageSize()),
		After:      after,
	})
	if err != nil {
		return nil, mapError(err)
	}
	users := make([]*userv1.User, len(result.Users))
	for index := range result.Users {
		users[index] = readUserToProto(result.Users[index])
	}
	return &userv1.ListResponse{
		Users:         users,
		NextPageToken: encodePageToken(result.NextCursor),
	}, nil
}
