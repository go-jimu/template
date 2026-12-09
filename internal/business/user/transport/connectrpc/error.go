package connectrpc

import (
	"context"
	"errors"

	"connectrpc.com/connect/v2"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/samber/oops"
)

// mapError translates an Application error into a Connect error that sends only messages the client can act on, matching an unknown commit outcome before a context end, since a canceled commit may have committed.
func mapError(err error) error {
	switch {
	case errors.Is(err, transaction.ErrOutcomeUnknown):
		return connect.NewError(connect.CodeUnknown,
			"outcome unknown; retry with the same request_id, or check before retrying a request without one").WithCause(err)
	case errors.Is(err, idempotency.ErrInProgress), errors.Is(err, idempotency.ErrLeaseLost):
		return connect.NewError(connect.CodeAborted, "a request with this request_id is still running; retry later").WithCause(err)
	case errors.Is(err, idempotency.ErrFingerprintMismatch):
		return connect.NewError(connect.CodeInvalidArgument, "request_id was already used for a different request").WithCause(err)
	case errors.Is(err, transaction.ErrConflict):
		return connect.NewError(connect.CodeAborted, "transaction conflict; retry").WithCause(err)
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, "request canceled").WithCause(err)
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, "request deadline exceeded").WithCause(err)
	case errors.Is(err, domain.ErrUserNotFound):
		return publicError(connect.CodeNotFound, domain.ErrUserNotFound, err)
	case errors.Is(err, domain.ErrInvalidUser):
		return publicError(connect.CodeInvalidArgument, domain.ErrInvalidUser, err)
	case errors.Is(err, domain.ErrInvalidPassword):
		return publicError(connect.CodeInvalidArgument, domain.ErrInvalidPassword, err)
	case errors.Is(err, domain.ErrPasswordMismatch):
		return publicError(connect.CodeFailedPrecondition, domain.ErrPasswordMismatch, err)
	case errors.Is(err, domain.ErrConcurrentModification):
		return publicError(connect.CodeAborted, domain.ErrConcurrentModification, err)
	default:
		return connect.NewError(connect.CodeInternal, "internal server error").WithCause(err)
	}
}

// invalidArgument rejects a malformed request, sending err's public message and keeping err as the cause for the log.
func invalidArgument(err error) *connect.Error {
	return connect.NewError(connect.CodeInvalidArgument, oops.GetPublic(err, err.Error())).WithCause(err)
}

// publicError sends the domain error's own message to the client under code, keeping err, which may carry diagnostics, as the cause for the log.
func publicError(code connect.Code, public, err error) *connect.Error {
	return connect.NewError(code, public.Error()).WithCause(err)
}
