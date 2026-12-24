package search

import (
	"testing"
	"time"
)

// Past what a duration holds, an age wrapped around and could land in the future.
func TestAnAgeTooLongIsRefused(t *testing.T) {
	for _, q := range []string{"last_seen:<200000d", "last_seen:>99999999w"} {
		n, err := Parse(q)
		if err != nil {
			t.Fatal(err)
		}
		if c, err := Compile(n, time.Now()); err == nil {
			t.Errorf("%s compiled to %v", q, c.Args)
		}
	}
	if _, ok := age("90000d"); !ok {
		t.Error("an age that fits is refused")
	}
}
