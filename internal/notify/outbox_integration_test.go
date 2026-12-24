//go:build integration

package notify

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/store/storetest"
)

func TestEventsOfAGroupJoinItsOpenWindow(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	e := Event{Kind: KindSavedSearch, Group: "search:1", Title: "Old Jenkins", Window: SavedSearchWindow}

	e.Items, e.Count = []string{"a.acme.com"}, 1
	enqueue(t, st, e, c.now())
	c.add(10 * time.Minute)
	e.Items, e.Count = []string{"b.acme.com", "c.acme.com"}, 2
	enqueue(t, st, e, c.now())
	if got := notifications(t, st); len(got) != 1 || got[0].Total != 3 || len(got[0].Items) != 3 {
		t.Fatalf("one window, three items: got %+v", got)
	}
	// The window is trailing from its first event: past it, a new one opens.
	c.add(6 * time.Minute)
	e.Items, e.Count = []string{"d.acme.com"}, 1
	enqueue(t, st, e, c.now())
	if got := notifications(t, st); len(got) != 2 {
		t.Fatalf("after the window, a second notification: got %d", len(got))
	}
}

func TestItemsAreCappedButCounted(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	e := Event{Kind: KindSavedSearch, Group: "search:1", Title: "All", Items: slices.Repeat([]string{"h"}, 8), Window: time.Minute}
	enqueue(t, st, e, c.now())
	e.Count = 17 // the event lists part of what it counts
	enqueue(t, st, e, c.now())
	got := notifications(t, st)
	if len(got) != 1 || len(got[0].Items) != MaxItems || got[0].Total != 25 {
		t.Fatalf("got %+v, want %d items of 25", got, MaxItems)
	}
}

// A message already tried is closed: a channel may have it, and would never
// get what joins it.
func TestAnEventDoesNotJoinAMessageWaitingForItsRetry(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	ok, down := &recorder{name: "discord"}, &recorder{name: "webhook", fails: 1}
	s := &Sender{Q: st.Q, Channels: []Channel{ok, down}, Log: quiet, Now: c.now}
	e := Event{Kind: KindSavedSearch, Group: "search:1", Title: "Hosts", Items: []string{"a"}, Window: time.Minute}
	enqueue(t, st, e, c.now())
	c.add(time.Minute)
	pass(t, s)
	e.Items = []string{"b"}
	enqueue(t, st, e, c.now())
	for range 3 {
		c.add(time.Hour)
		pass(t, s)
	}
	if ok.got != 2 || down.got != 3 {
		t.Fatalf("discord got %d, webhook %d: want both events on each, 2 and 3 with the retry", ok.got, down.got)
	}
}

type joining struct{ join func() }

func (joining) Name() string { return "joining" }
func (j joining) Send(context.Context, Message) error {
	j.join()
	return nil
}

// An event whose clock was read before the window closed must not join a
// message on its way: it would be counted and never sent.
func TestAnEventDoesNotJoinAMessageOnItsWay(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	e := Event{Kind: KindSavedSearch, Group: "search:1", Title: "Hosts", Items: []string{"a"}, Window: time.Minute}
	enqueue(t, st, e, c.now())
	early := c.now().Add(59 * time.Second)
	c.add(time.Minute)
	s := &Sender{Q: st.Q, Log: quiet, Now: c.now, Channels: []Channel{joining{func() {
		e.Items = []string{"b"}
		enqueue(t, st, e, early)
	}}}}
	pass(t, s)
	if got := notifications(t, st); len(got) != 2 || got[0].SentAt != nil || got[1].Total != 1 {
		t.Fatalf("want the second event in a message of its own: %+v", got)
	}
}
