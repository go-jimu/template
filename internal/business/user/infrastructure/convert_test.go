package infrastructure

import (
	"bytes"
	"errors"
	"testing"

	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/google/uuid"
)

func TestUserFromDOMapsPersistedAggregate(t *testing.T) {
	data := &userDO{
		ID:       uuid.Must(uuid.NewV7()).String(),
		Name:     "Alice",
		Email:    "alice@example.com",
		Password: []byte("persisted-hash"),
		Version:  3,
	}

	user, err := userFromDO(data)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != data.ID || user.Name != data.Name || user.Email != data.Email {
		t.Fatalf("mapped User = %#v", user)
	}
	if !bytes.Equal(user.HashedPassword, data.Password) || user.Version != data.Version {
		t.Fatalf("mapped credentials/version = %q/%d", user.HashedPassword, user.Version)
	}
	if events := user.Events.Drain(); len(events) != 0 {
		t.Fatalf("restored event count = %d, want 0", len(events))
	}
}

func TestConvertCopiesPasswordHash(t *testing.T) {
	data := &userDO{ID: uuid.Must(uuid.NewV7()).String(), Name: "Alice", Email: "alice@example.com", Password: []byte("hash"), Version: 1}
	user, err := userFromDO(data)
	if err != nil {
		t.Fatal(err)
	}
	data.Password[0] = 'X'
	if string(user.HashedPassword) != "hash" {
		t.Fatalf("aggregate hash changed with the DO: %q", user.HashedPassword)
	}
	back := userToDO(user)
	back.Password[0] = 'Y'
	if string(user.HashedPassword) != "hash" {
		t.Fatalf("aggregate hash changed with the DO: %q", user.HashedPassword)
	}
}

// A structurally broken row is errCorruptUser and never matches
// domain.ErrInvalidUser.
func TestUserFromDORejectsCorruptRowsAsServerFaults(t *testing.T) {
	for _, tc := range []struct {
		name string
		data *userDO
	}{
		{"invalid version", &userDO{ID: uuid.Must(uuid.NewV7()).String(), Name: "Alice", Email: "alice@example.com", Password: []byte("hash"), Version: 0}},
		{"no id", &userDO{Name: "Alice", Email: "alice@example.com", Password: []byte("hash"), Version: 1}},
		{"no password hash", &userDO{ID: uuid.Must(uuid.NewV7()).String(), Name: "Alice", Email: "alice@example.com", Version: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := userFromDO(tc.data)
			if !errors.Is(err, errCorruptUser) {
				t.Fatalf("userFromDO() error = %v, want %v", err, errCorruptUser)
			}
			if errors.Is(err, domain.ErrInvalidUser) {
				t.Fatalf("userFromDO() error = %v matches %v, the caller's fault", err, domain.ErrInvalidUser)
			}
		})
	}
}

// A row written under looser rules restores: business invariants are checked
// when a User is created or changed, not when it is read.
func TestUserFromDORestoresRowsBeyondCurrentRules(t *testing.T) {
	data := &userDO{ID: uuid.Must(uuid.NewV7()).String(), Name: "A name longer than today's limit", Email: "legacy-address", Password: []byte("hash"), Version: 1}
	user, err := userFromDO(data)
	if err != nil {
		t.Fatalf("userFromDO() error = %v", err)
	}
	if user.Name != data.Name || user.Email != data.Email {
		t.Fatalf("restored User = %#v", user)
	}
}
