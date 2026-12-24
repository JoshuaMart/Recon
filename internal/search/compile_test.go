package search

import (
	"testing"
	"time"
)

// A target answers what it likes, 999 included. The status facet turns it into
// a class, which the language must then take.
func TestStatusClassIsAnyDigit(t *testing.T) {
	n, err := Parse("status:9xx")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Compile(n, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Args) != 2 || c.Args[0] != 900 || c.Args[1] != 999 {
		t.Errorf("args = %v, want 900 and 999", c.Args)
	}
	if n, _ = Parse("status:zxx"); n != nil {
		if _, err := Compile(n, time.Now()); err == nil {
			t.Error("status:zxx compiled")
		}
	}
}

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
