package search

import (
	"encoding/base64"
	"errors"
	"strings"
	"time"
)

// ErrBadCursor is a cursor that does not belong to this view, or that does
// not decode: a walk that would restart or skip, refused rather than served.
var ErrBadCursor = errors.New("cursor does not belong to this view")

// feedCursor marks the cursors of the changes feed, as a view marks its own.
const feedCursor = "feed"

// encodeCursor names the last row of a page: what was walked, the time it is
// ordered by, and its id.
func encodeCursor(walk string, t time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(walk + "|" + t.UTC().Format(time.RFC3339Nano) + "|" + id))
}

// decodeCursor reads the cursor of a walk, parse its id.
func decodeCursor[ID any](walk, s string, parse func(string) (ID, error)) (time.Time, ID, error) {
	var none ID
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, none, ErrBadCursor
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || parts[0] != walk {
		return time.Time{}, none, ErrBadCursor
	}
	t, err := time.Parse(time.RFC3339Nano, parts[1])
	if err != nil {
		return time.Time{}, none, ErrBadCursor
	}
	id, err := parse(parts[2])
	if err != nil {
		return time.Time{}, none, ErrBadCursor
	}
	return t, id, nil
}
