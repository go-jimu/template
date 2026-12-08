package database_test

import (
	"errors"
	"testing"
	"time"

	"github.com/go-jimu/template/internal/pkg/database"
)

// at is a time with sub-millisecond precision, which storage drops.
var at = time.Date(2026, 12, 8, 15, 33, 10, 123_456_789, time.UTC)

// Intent: a Timestamp round-trips as Unix milliseconds through both paths
// xorm may take, database/sql's Valuer and Scanner and its own Conversion.
func TestTimestampRoundTrip(t *testing.T) {
	want := at.Truncate(time.Millisecond)

	value, err := database.NewTimestamp(at).Value()
	if err != nil || value != want.UnixMilli() {
		t.Fatalf("Value() = %v, %v, want %d", value, err, want.UnixMilli())
	}
	var scanned database.Timestamp
	if err = scanned.Scan(value); err != nil || !scanned.Time.Equal(want) {
		t.Fatalf("Scan(%v) = %v, %v, want %v", value, scanned.Time, err, want)
	}

	data, err := database.NewTimestamp(at).ToDB()
	if err != nil {
		t.Fatal(err)
	}
	var converted database.Timestamp
	if err = converted.FromDB(data); err != nil || !converted.Time.Equal(want) {
		t.Fatalf("FromDB(%q) = %v, %v, want %v", data, converted.Time, err, want)
	}
}

// Intent: UnixEpoch is stored as 0, the deleted_at of a live row.
func TestUnixEpochIsZero(t *testing.T) {
	if value, _ := database.NewTimestamp(database.UnixEpoch).Value(); value != int64(0) {
		t.Fatalf("Value() of UnixEpoch = %v, want 0", value)
	}
}

// Intent: a NOT NULL Timestamp rejects NULL and values that are not Unix
// milliseconds, instead of reading them as some time.
func TestTimestampRejectsUnexpectedValues(t *testing.T) {
	for _, src := range []any{nil, "1700000000000", []byte("soon"), 1.5} {
		var ts database.Timestamp
		if err := ts.Scan(src); !errors.Is(err, database.ErrUnexpectedType) {
			t.Errorf("Scan(%#v) = %v, want %v", src, err, database.ErrUnexpectedType)
		}
	}
	var ts database.Timestamp
	if err := ts.FromDB(nil); !errors.Is(err, database.ErrUnexpectedType) {
		t.Errorf("FromDB(nil) = %v, want %v", err, database.ErrUnexpectedType)
	}
}

// Intent: a NullTimestamp maps the zero time to NULL and NULL to invalid on
// both paths, and round-trips a valid time as Unix milliseconds.
func TestNullTimestamp(t *testing.T) {
	invalid := database.NewNullTimestamp(time.Time{})
	if invalid.Valid {
		t.Fatal("NewNullTimestamp(zero) is valid")
	}
	if value, err := invalid.Value(); value != nil || err != nil {
		t.Fatalf("Value() of invalid = %v, %v, want nil", value, err)
	}
	if data, err := invalid.ToDB(); data != nil || err != nil {
		t.Fatalf("ToDB() of invalid = %q, %v, want nil", data, err)
	}

	want := at.Truncate(time.Millisecond)
	valid := database.NewNullTimestamp(at)
	value, err := valid.Value()
	if err != nil {
		t.Fatal(err)
	}
	var scanned database.NullTimestamp
	if err = scanned.Scan(value); err != nil || !scanned.Valid || !scanned.Time.Equal(want) {
		t.Fatalf("Scan(%v) = %+v, %v, want valid %v", value, scanned, err, want)
	}
	data, err := valid.ToDB()
	if err != nil {
		t.Fatal(err)
	}
	var converted database.NullTimestamp
	if err = converted.FromDB(data); err != nil || !converted.Valid || !converted.Time.Equal(want) {
		t.Fatalf("FromDB(%q) = %+v, %v, want valid %v", data, converted, err, want)
	}

	// A reused value read as NULL forgets its earlier time.
	if err = scanned.Scan(nil); err != nil || scanned != (database.NullTimestamp{}) {
		t.Fatalf("Scan(nil) = %+v, %v, want invalid", scanned, err)
	}
	if err = converted.FromDB(nil); err != nil || converted != (database.NullTimestamp{}) {
		t.Fatalf("FromDB(nil) = %+v, %v, want invalid", converted, err)
	}
}
