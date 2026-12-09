package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/idempotency/idempotencytest"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/components/transaction/transactiontest"
	"github.com/go-jimu/template/internal/business/user/application"
)

func createAlice(requestID string) application.CreateUser {
	return application.CreateUser{
		RequestID: requestID, Name: "Alice", Password: "current-pass", Email: "alice@example.com",
	}
}

// A retried registration, such as one whose reply was lost, returns the first one's User.
func TestCreateUserReplaysARetriedRequest(t *testing.T) {
	repository := &repositoryFake{}
	dispatcher := &dispatcherFake{}
	app, driver := newApplication(t, repository, dispatcher)

	first, err := app.CreateUser(context.Background(), createAlice("request-1"))
	if err != nil {
		t.Fatal(err)
	}
	retry := createAlice("request-1")
	retry.Email = " ALICE@example.com "
	retry.Password = "another-pass"
	replayed, err := app.CreateUser(context.Background(), retry)
	if err != nil {
		t.Fatal(err)
	}

	if *replayed != *first {
		t.Fatalf("replayed User = %#v, want the first %#v", replayed, first)
	}
	if repository.saveCalls != 1 || len(dispatcher.events) != 1 {
		t.Fatalf("saves/events = %d/%d, want one registration", repository.saveCalls, len(dispatcher.events))
	}
	if len(driver.Transactions()) != 1 {
		t.Fatalf("transactions = %d, want 1: a replay opens none", len(driver.Transactions()))
	}
}

// Rejects a request ID reused for another User.
func TestCreateUserRejectsARequestIDReusedForAnotherUser(t *testing.T) {
	repository := &repositoryFake{}
	app, _ := newApplication(t, repository, &dispatcherFake{})
	if _, err := app.CreateUser(context.Background(), createAlice("request-1")); err != nil {
		t.Fatal(err)
	}

	other := createAlice("request-1")
	other.Email = "bob@example.com"
	_, err := app.CreateUser(context.Background(), other)
	if !errors.Is(err, idempotency.ErrFingerprintMismatch) {
		t.Fatalf("CreateUser() error = %v, want %v", err, idempotency.ErrFingerprintMismatch)
	}
	if repository.saveCalls != 1 {
		t.Fatalf("saves = %d, want only the first", repository.saveCalls)
	}
}

// A rolled-back registration leaves its request ID free for the retry.
func TestCreateUserRetriesARolledBackRequest(t *testing.T) {
	repository := &repositoryFake{saveErr: errors.New("database unavailable")}
	app, driver := newApplication(t, repository, &dispatcherFake{})
	if _, err := app.CreateUser(context.Background(), createAlice("request-1")); err == nil {
		t.Fatal("CreateUser() = nil error, want the save error")
	}

	repository.saveErr = nil
	if _, err := app.CreateUser(context.Background(), createAlice("request-1")); err != nil {
		t.Fatalf("retry after rollback: %v", err)
	}
	if repository.saveCalls != 2 || driver.Last().State() != transactiontest.Committed {
		t.Fatalf("saves = %d, last transaction %s, want the retry committed", repository.saveCalls, driver.Last().State())
	}
}

// An invalid registration is rejected before the Guard records its request ID.
func TestCreateUserRejectsInvalidInputBeforeTakingTheRequestID(t *testing.T) {
	repository := &repositoryFake{}
	app, _ := newApplication(t, repository, &dispatcherFake{})
	invalid := createAlice("request-1")
	invalid.Password = "short"
	if _, err := app.CreateUser(context.Background(), invalid); err == nil {
		t.Fatal("CreateUser() = nil error, want the password rejected")
	}

	if _, err := app.CreateUser(context.Background(), createAlice("request-1")); err != nil {
		t.Fatalf("corrected request with the same ID: %v", err)
	}
}

// After an unknown commit outcome, a retry waits while the lease is held and registers the User once it runs out.
func TestCreateUserRetryAfterAnUnknownCommitOutcome(t *testing.T) {
	driver := new(transactiontest.Driver)
	manager, err := transaction.NewManager(driver)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	guard, err := idempotency.New(&idempotencytest.Store{Manager: manager},
		idempotency.WithTransactor(manager),
		idempotency.WithLease(30*time.Second),
		idempotency.WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	repository := &repositoryFake{}
	app := application.NewApplication(manager, repository, &dispatcherFake{}, guard)

	driver.FailNextCommit(errors.New("connection lost during COMMIT"))
	if _, err = app.CreateUser(context.Background(), createAlice("request-1")); !errors.Is(err, transaction.ErrOutcomeUnknown) {
		t.Fatalf("CreateUser() error = %v, want %v", err, transaction.ErrOutcomeUnknown)
	}
	if _, err = app.CreateUser(context.Background(), createAlice("request-1")); !errors.Is(err, idempotency.ErrInProgress) {
		t.Fatalf("retry within the lease: error = %v, want %v", err, idempotency.ErrInProgress)
	}

	now = now.Add(31 * time.Second)
	if _, err = app.CreateUser(context.Background(), createAlice("request-1")); err != nil {
		t.Fatalf("retry after the lease: %v", err)
	}
	if repository.saveCalls != 2 || driver.Last().State() != transactiontest.Committed {
		t.Fatalf("saves = %d, last transaction %s, want the retry committed", repository.saveCalls, driver.Last().State())
	}
}
