package connectrpc

import (
	"context"
	"errors"

	"connectrpc.com/connect/v2"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/user/domain"
)

// mapError translates an Application error into the Connect error sent to the
// client. Outcomes the client can act on carry the error's message; any other
// error becomes CodeInternal with a fixed message. The original error stays
// the cause, never sent but visible to errors.Is and the interceptor's log.
//
// Transaction outcomes and context ends carry a fixed message, since they
// wrap the driver's or the network's error, such as a dial address. An
// unknown commit outcome is matched first: a commit cut short by a canceled
// ctx may still have committed. A request with a request ID retries with the
// same ID, which replays it if it committed; any other request checks before
// it retries. A request whose request ID is held, by a running request or by
// a lease outliving an unknown outcome, or whose lease ran out mid-request,
// is aborted: the same request retried later replays or runs again.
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
		return publicError(connect.CodeNotFound, err)
	case errors.Is(err, domain.ErrInvalidUser), errors.Is(err, domain.ErrInvalidPassword):
		return publicError(connect.CodeInvalidArgument, err)
	case errors.Is(err, domain.ErrPasswordMismatch):
		return publicError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, domain.ErrConcurrentModification):
		return publicError(connect.CodeAborted, err)
	default:
		return connect.NewError(connect.CodeInternal, "internal server error").WithCause(err)
	}
}

// publicError sends err's message to the client under code and keeps err as
// the cause, so its fields reach the log.
func publicError(code connect.Code, err error) *connect.Error {
	return connect.NewError(code, err.Error()).WithCause(err)
}
