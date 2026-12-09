package connectrpc_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/idempotency/idempotencytest"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/components/transaction/transactiontest"
	userv1 "github.com/go-jimu/template/gen/user/private/v1"
	"github.com/go-jimu/template/gen/user/private/v1/userv1connect"
	"github.com/go-jimu/template/internal/business/user/application"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
	userconnectrpc "github.com/go-jimu/template/internal/business/user/transport/connectrpc"
)

type savingRepository struct {
	saves int
	saved *domain.User
}

func (r *savingRepository) Get(_ context.Context, id string) (*domain.User, error) {
	if r.saved == nil || r.saved.ID != id {
		return nil, domain.ErrUserNotFound
	}
	return r.saved, nil
}

func (r *savingRepository) Save(_ context.Context, user *domain.User) error {
	r.saves++
	r.saved = user
	return nil
}

type discardingDispatcher struct{}

func (discardingDispatcher) Dispatch(context.Context, event.Event) error      { return nil }
func (discardingDispatcher) DispatchAll(context.Context, []event.Event) error { return nil }
func (discardingDispatcher) Close(context.Context) error                      { return nil }

// newCreateClient serves UserService over a real Application, Guard, and
// in-memory idempotency store.
func newCreateClient(t *testing.T, repository domain.Repository) userv1connect.UserServiceClient {
	t.Helper()
	manager, err := transaction.NewManager(new(transactiontest.Driver))
	if err != nil {
		t.Fatal(err)
	}
	guard, err := idempotency.New(&idempotencytest.Store{Manager: manager}, idempotency.WithTransactor(manager))
	if err != nil {
		t.Fatal(err)
	}
	app := application.NewApplication(manager, repository, discardingDispatcher{}, guard)
	registry := connect.NewServer()
	userv1connect.RegisterUserServiceHandler(registry, userconnectrpc.NewHandler(app, query.NewUsers(&queryRepositoryStub{})))
	mux := http.NewServeMux()
	connecthttp.Mount(mux, registry)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return userv1connect.NewUserServiceClient(connect.NewClient(connecthttp.NewTransport(server.Client(), server.URL)))
}

func createRequest(requestID string) *userv1.CreateRequest {
	return &userv1.CreateRequest{
		RequestId: requestID, Name: "Alice", Password: "current-pass", Email: "alice@example.com",
	}
}

// Intent: a registration without a UUID request_id is rejected before it
// reaches the Application, since a retry could not be told apart from it.
func TestCreateRequiresAUUIDRequestID(t *testing.T) {
	repository := &savingRepository{}
	client := newCreateClient(t, repository)
	for _, requestID := range []string{"", "request-1", "00000000-0000-0000-0000-000000000000"} {
		_, err := client.Create(context.Background(), createRequest(requestID))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("request_id %q: Connect code = %s, want %s", requestID, connect.CodeOf(err), connect.CodeInvalidArgument)
		}
	}
	if repository.saves != 0 {
		t.Fatalf("saves = %d, want none", repository.saves)
	}
}

// Intent: a retry carrying the same UUID in another written form, such as
// upper case, replays the registration instead of making a second User.
func TestCreateReplaysARetryOfTheSameUUID(t *testing.T) {
	repository := &savingRepository{}
	client := newCreateClient(t, repository)
	const requestID = "0193b1c4-5a4e-7c3a-9f1e-2d6b8a4c1e70"

	first, err := client.Create(context.Background(), createRequest(requestID))
	if err != nil {
		t.Fatal(err)
	}
	retry, err := client.Create(context.Background(), createRequest(strings.ToUpper(requestID)))
	if err != nil {
		t.Fatal(err)
	}
	if retry.GetUser().GetId() != first.GetUser().GetId() || repository.saves != 1 {
		t.Fatalf("retry User %q after %d saves, want the first %q after 1",
			retry.GetUser().GetId(), repository.saves, first.GetUser().GetId())
	}

	reused := createRequest(requestID)
	reused.Email = "bob@example.com"
	if _, err = client.Create(context.Background(), reused); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("reused request_id: Connect code = %s, want %s", connect.CodeOf(err), connect.CodeInvalidArgument)
	}
}
