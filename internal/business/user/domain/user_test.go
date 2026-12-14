package domain_test

import (
	"errors"
	"testing"

	"github.com/go-jimu/template/internal/business/user/domain"
)

func TestNewUserCreatesValidAggregateAndRecordsFact(t *testing.T) {
	user, err := domain.NewUser("  Alice  ", "correct-horse", "ALICE@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if user.Name != "Alice" || user.Email != "alice@example.com" {
		t.Fatalf("normalized user = %q/%q", user.Name, user.Email)
	}
	if user.Version != 0 {
		t.Fatalf("new User version = %d, want 0", user.Version)
	}

	events := user.Events.Drain()
	if len(events) != 1 {
		t.Fatalf("event count = %d, want 1", len(events))
	}
	created, ok := events[0].(domain.UserCreated)
	if !ok {
		t.Fatalf("event type = %T, want domain.UserCreated", events[0])
	}
	if created.UserID != user.ID || created.Email != user.Email || created.OccurredAt.IsZero() {
		t.Fatalf("created event = %#v", created)
	}
	if events = user.Events.Drain(); len(events) != 0 {
		t.Fatalf("second drain count = %d, want 0", len(events))
	}
}

func TestNewUserRejectsInvalidPassword(t *testing.T) {
	_, err := domain.NewUser("Alice", "short", "alice@example.com")
	if !errors.Is(err, domain.ErrInvalidPassword) {
		t.Fatalf("NewUser() error = %v, want %v", err, domain.ErrInvalidPassword)
	}
}

func TestNewUserAllowsEmailsUpTo254Characters(t *testing.T) {
	longEmail := "first.last.name.with.department@subdomain.enterprise-example.com"
	if _, err := domain.NewUser("Alice", "correct-horse", longEmail); err != nil {
		t.Fatalf("NewUser() rejected valid 64-char email: %v", err)
	}
	tooLongEmail := "a" + string(make([]byte, 250)) + "@example.com"
	if _, err := domain.NewUser("Alice", "correct-horse", tooLongEmail); !errors.Is(err, domain.ErrInvalidUser) {
		t.Fatalf("NewUser() error = %v, want %v", err, domain.ErrInvalidUser)
	}
}

func TestChangePasswordProtectsCurrentCredential(t *testing.T) {
	user, err := domain.NewUser("Alice", "current-pass", "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	user.Events.Drain()

	if err = user.ChangePassword("wrong-pass", "replacement-pass"); !errors.Is(err, domain.ErrPasswordMismatch) {
		t.Fatalf("wrong current password error = %v", err)
	}
	if events := user.Events.Drain(); len(events) != 0 {
		t.Fatalf("rejected change recorded %v, want no event", events)
	}
	if err = user.ChangePassword("current-pass", "replacement-pass"); err != nil {
		t.Fatal(err)
	}
	events := user.Events.Drain()
	changed, ok := events[0].(domain.PasswordChanged)
	if len(events) != 1 || !ok || changed.UserID != user.ID || changed.OccurredAt.IsZero() {
		t.Fatalf("change recorded %v, want one PasswordChanged of %s", events, user.ID)
	}
	if err = user.ChangePassword("replacement-pass", "third-password"); err != nil {
		t.Fatalf("new credential was not installed: %v", err)
	}
}
