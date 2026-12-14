package database_test

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/go-jimu/template/internal/pkg/runtime/database"
)

// at has sub-millisecond precision, which storage drops.
var at = time.Date(2026, 12, 8, 15, 33, 10, 123_456_789, time.UTC)

// A Timestamp round-trips as Unix milliseconds through database/sql as an
// integer and as decimal text.
func TestTimestampRoundTrip(t *testing.T) {
	want := at.Truncate(time.Millisecond)

	value, err := database.NewTimestamp(at).Value()
	if err != nil || value != want.UnixMilli() {
		t.Fatalf("Value() = %v, %v, want %d", value, err, want.UnixMilli())
	}
	var scanned database.Timestamp
	if err = scanned.Scan(value); err != nil || !scanned.Time.Equal(want) || scanned.Time.Location() != time.UTC {
		t.Fatalf("Scan(%v) = %v (%v), %v, want %v (UTC)", value, scanned.Time, scanned.Time.Location(), err, want)
	}

	text := strconv.AppendInt(nil, want.UnixMilli(), 10)
	var fromText database.Timestamp
	if err = fromText.Scan(text); err != nil || !fromText.Time.Equal(want) || fromText.Time.Location() != time.UTC {
		t.Fatalf("Scan(%q) = %v (%v), %v, want %v (UTC)", text, fromText.Time, fromText.Time.Location(), err, want)
	}
}

// UnixEpoch is stored as 0 in UTC.
func TestUnixEpochIsZero(t *testing.T) {
	if database.UnixEpoch.Location() != time.UTC {
		t.Fatalf("UnixEpoch location = %v, want UTC", database.UnixEpoch.Location())
	}
	if value, _ := database.NewTimestamp(database.UnixEpoch).Value(); value != int64(0) {
		t.Fatalf("Value() of UnixEpoch = %v, want 0", value)
	}
}

// A Timestamp rejects NULL and values that are not Unix milliseconds.
func TestTimestampRejectsUnexpectedValues(t *testing.T) {
	for _, src := range []any{nil, "1700000000000", []byte("soon"), 1.5} {
		var ts database.Timestamp
		if err := ts.Scan(src); !errors.Is(err, database.ErrUnexpectedType) {
			t.Errorf("Scan(%#v) = %v, want %v", src, err, database.ErrUnexpectedType)
		}
	}
}

// A NullTimestamp maps the zero time and NULL to invalid, and a reused value
// read as NULL forgets its time.
func TestNullTimestamp(t *testing.T) {
	invalid := database.NewNullTimestamp(time.Time{})
	if invalid.Valid {
		t.Fatal("NewNullTimestamp(zero) is valid")
	}
	if value, err := invalid.Value(); value != nil || err != nil {
		t.Fatalf("Value() of invalid = %v, %v, want nil", value, err)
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
	text := strconv.AppendInt(nil, want.UnixMilli(), 10)
	var fromText database.NullTimestamp
	if err = fromText.Scan(text); err != nil || !fromText.Valid || !fromText.Time.Equal(want) {
		t.Fatalf("Scan(%q) = %+v, %v, want valid %v", text, fromText, err, want)
	}

	if err = scanned.Scan(nil); err != nil || scanned != (database.NullTimestamp{}) {
		t.Fatalf("Scan(nil) = %+v, %v, want invalid", scanned, err)
	}
}
