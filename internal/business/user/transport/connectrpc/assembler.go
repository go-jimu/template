package connectrpc

import (
	"encoding/base64"

	userv1 "github.com/go-jimu/template/gen/user/private/v1"
	userpublicv1 "github.com/go-jimu/template/gen/user/public/v1"
	"github.com/go-jimu/template/internal/business/user/application"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/google/uuid"
	"github.com/samber/oops"
)

// parseUserID returns the canonical form of id, or an error for field whose
// public message the client sees: a User ID is a UUID, and a repository takes
// one in any spelling as the same key.
func parseUserID(field, id string) (string, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", oops.With("field", field).Public(field + " must be a UUID").Wrap(err)
	}
	return parsed.String(), nil
}

func userToProto(user *application.User) *userv1.User {
	return &userv1.User{Id: user.ID, Name: user.Name, Email: user.Email}
}

func readUserToProto(user query.User) *userv1.User {
	return &userv1.User{Id: user.ID, Name: user.Name, Email: user.Email}
}

// readUserToProfile maps a read model to the public profile, which leaves out the email.
func readUserToProfile(user query.User) *userpublicv1.Profile {
	return &userpublicv1.Profile{Id: user.ID, Name: user.Name}
}

// encodePageToken keeps the cursor opaque to clients.
func encodePageToken(cursor string) string {
	if cursor == "" {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(cursor))
}

// decodePageToken returns the cursor, a User ID or empty for the first page,
// or a page_token error whose public message the client sees.
func decodePageToken(token string) (string, error) {
	if token == "" {
		return "", nil
	}
	errs := oops.With("field", "page_token").Public("page_token is malformed")
	cursor, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", errs.Wrap(err)
	}
	parsed, err := uuid.Parse(string(cursor))
	if err != nil {
		return "", errs.Wrap(err)
	}
	return parsed.String(), nil
}
