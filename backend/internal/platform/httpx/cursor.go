package httpx

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Page size bounds shared by every list endpoint.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Cursor marks a position in a list ordered by (At, ID), or by (N, At, ID)
// for lists ranked by a count first. It is opaque to clients: base64url of
// a small JSON object.
type Cursor struct {
	N  int64     `json:"n,omitempty"`
	At time.Time `json:"t"`
	ID uuid.UUID `json:"id"`
}

// EncodeCursor returns the opaque form of c.
func EncodeCursor(c Cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeCursor parses an opaque cursor. A nil or empty input means "first
// page" and returns nil.
func DecodeCursor(s *string) (*Cursor, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(*s)
	if err != nil {
		return nil, Validation("", FieldError{Field: "cursor", Message: "is not a valid cursor"})
	}
	var c Cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == uuid.Nil || c.At.IsZero() {
		return nil, Validation("", FieldError{Field: "cursor", Message: "is not a valid cursor"})
	}
	return &c, nil
}

// PageSize clamps a requested limit to [1, MaxPageSize].
func PageSize(limit *int) int {
	if limit == nil || *limit < 1 {
		return DefaultPageSize
	}
	if *limit > MaxPageSize {
		return MaxPageSize
	}
	return *limit
}

// RowLimit is the SQL LIMIT for a page: one row more than the page size,
// to tell whether another page follows. The size is clamped to
// MaxPageSize, so the conversion cannot overflow.
func RowLimit(size int) int32 {
	if size < 1 || size > MaxPageSize {
		size = MaxPageSize
	}
	return int32(size) + 1
}

// Page is one page of results with the cursor for the next one.
type Page[T any] struct {
	Items      []T
	NextCursor *string
}

// BuildPage trims a slice fetched with limit+1 rows into a page. key
// returns the ordering position of an item.
func BuildPage[T any](rows []T, limit int, key func(T) Cursor) Page[T] {
	if len(rows) <= limit {
		return Page[T]{Items: rows}
	}
	items := rows[:limit]
	next := EncodeCursor(key(items[len(items)-1]))
	return Page[T]{Items: items, NextCursor: &next}
}
