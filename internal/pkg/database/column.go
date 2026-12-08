package database

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/samber/oops"
	"xorm.io/xorm/convert"
)

type (
	// Timestamp is a time stored as Unix milliseconds in a BIGINT NOT NULL
	// column. Precision below a millisecond is dropped, and a scanned Time is
	// in the local time zone.
	Timestamp struct {
		Time time.Time
	}

	// NullTimestamp is a [Timestamp] in a nullable BIGINT column: NULL reads
	// and writes as Valid false.
	NullTimestamp struct {
		Time  time.Time
		Valid bool
	}
)

var (
	_ sql.Scanner        = (*Timestamp)(nil)
	_ driver.Valuer      = Timestamp{}
	_ convert.Conversion = (*Timestamp)(nil)
	_ sql.Scanner        = (*NullTimestamp)(nil)
	_ driver.Valuer      = NullTimestamp{}
	_ convert.Conversion = (*NullTimestamp)(nil)
)

var (
	// ErrUnexpectedType means a column value is neither an integer nor
	// decimal text, or is NULL where a [Timestamp] needs a value.
	ErrUnexpectedType = errors.New("unexpected data type")
	// UnixEpoch is the time stored as 0, such as the deleted_at of a row
	// that is not deleted.
	UnixEpoch = time.UnixMilli(0)
)

// NewTimestamp returns t as a [Timestamp].
func NewTimestamp(t time.Time) Timestamp {
	return Timestamp{Time: t}
}

// NewNullTimestamp returns t as a valid [NullTimestamp], or an invalid one,
// stored as NULL, when t is the zero time.
func NewNullTimestamp(t time.Time) NullTimestamp {
	if t.IsZero() {
		return NullTimestamp{}
	}
	return NullTimestamp{Time: t, Valid: true}
}

// Value returns the time in Unix milliseconds.
func (ts Timestamp) Value() (driver.Value, error) {
	return ts.Time.UnixMilli(), nil
}

// Scan reads Unix milliseconds, as an integer or decimal text.
func (ts *Timestamp) Scan(src any) error {
	t, err := parseMillis(src)
	if err != nil {
		return err
	}
	ts.Time = t
	return nil
}

// ToDB returns the time in Unix milliseconds as decimal text.
func (ts Timestamp) ToDB() ([]byte, error) {
	return strconv.AppendInt(nil, ts.Time.UnixMilli(), 10), nil
}

// FromDB reads Unix milliseconds from decimal text.
func (ts *Timestamp) FromDB(data []byte) error {
	return ts.Scan(data)
}

// Value returns the time in Unix milliseconds, or nil when ts is invalid.
func (ts NullTimestamp) Value() (driver.Value, error) {
	if !ts.Valid {
		return nil, nil
	}
	return ts.Time.UnixMilli(), nil
}

// Scan reads Unix milliseconds, as an integer or decimal text; NULL leaves
// ts invalid.
func (ts *NullTimestamp) Scan(src any) error {
	if src == nil {
		*ts = NullTimestamp{}
		return nil
	}
	t, err := parseMillis(src)
	if err != nil {
		return err
	}
	*ts = NullTimestamp{Time: t, Valid: true}
	return nil
}

// ToDB returns the time in Unix milliseconds as decimal text, or nil when ts
// is invalid.
func (ts NullTimestamp) ToDB() ([]byte, error) {
	if !ts.Valid {
		return nil, nil
	}
	return strconv.AppendInt(nil, ts.Time.UnixMilli(), 10), nil
}

// FromDB reads Unix milliseconds from decimal text; nil leaves ts invalid.
func (ts *NullTimestamp) FromDB(data []byte) error {
	if data == nil {
		*ts = NullTimestamp{}
		return nil
	}
	return ts.Scan(data)
}

// parseMillis reads Unix milliseconds from an integer, or from decimal text
// as a text-protocol driver or xorm's FromDB passes it.
func parseMillis(src any) (time.Time, error) {
	switch v := src.(type) {
	case int64:
		return time.UnixMilli(v), nil
	case []byte:
		ms, err := strconv.ParseInt(string(v), 10, 64)
		if err != nil {
			return time.Time{}, oops.With("source_type", "[]byte").Wrap(errors.Join(ErrUnexpectedType, err))
		}
		return time.UnixMilli(ms), nil
	default:
		return time.Time{}, oops.With("source_type", fmt.Sprintf("%T", src)).Wrap(ErrUnexpectedType)
	}
}
