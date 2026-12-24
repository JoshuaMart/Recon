//go:build integration

package notify

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/store/storetest"
)

// A message that never leaves is tried less and less often, then kept as failed
// with its last error: it must not be tried for ever.
func TestAMessageThatNeverLeavesIsGivenUp(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	down := &recorder{name: "webhook", fails: 100}
	s := &Sender{Q: st.Q, Channels: []Channel{down}, Log: quiet, Now: c.now}
	enqueue(t, st, Event{Kind: KindBroken, Group: "health:x", Title: "x is failing"}, c.now())
	for i, wait := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		pass(t, s)
		if n := notifications(t, st)[0]; n.SentAt != nil || n.LastError == nil {
			t.Fatalf("attempt %d: %+v, want it waiting", i+1, n)
		}
		c.add(wait - time.Second)
		pass(t, s)
		if down.got != i+1 {
			t.Fatalf("tried again less than %s after attempt %d", wait, i+1)
		}
		c.add(time.Second)
	}
	pass(t, s)
	c.add(24 * time.Hour)
	pass(t, s)
	n := notifications(t, st)[0]
	if down.got != 6 || n.Outcome == nil || *n.Outcome != "failed" || n.LastError == nil || *n.LastError != "webhook: boom" {
		t.Fatalf("%d attempts, %+v: want 6, and the last error kept", down.got, n)
	}
}

// Channels limit how often they are called: a burst leaves over several passes.
func TestABurstIsSpreadOverPasses(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	ch := &recorder{name: "discord"}
	s := &Sender{Q: st.Q, Channels: []Channel{ch}, Log: quiet, Now: c.now}
	for i := range maxPerPass + 1 {
		enqueue(t, st, Event{Kind: KindBroken, Group: fmt.Sprint("health:", i), Title: "x is failing"}, c.now())
	}
	for _, want := range []int{maxPerPass, maxPerPass + 1} {
		pass(t, s)
		if ch.got != want {
			t.Fatalf("%d messages left, want %d", ch.got, want)
		}
	}
}

func TestNoChannelKeepsTheNotification(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	enqueue(t, st, Event{Kind: KindBroken, Group: "health:x", Title: "x is failing"}, c.now())
	pass(t, &Sender{Q: st.Q, Log: quiet, Now: c.now})
	if n := notifications(t, st)[0]; n.SentAt == nil || *n.Outcome != "no_channel" {
		t.Fatalf("got %+v", n)
	}
}

func TestUnreachableChannelKeepsItsTokenOutOfTheError(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL + "/api/webhooks/1/secret-token"
	srv.Close() // refused from now on
	enqueue(t, st, Event{Kind: KindBroken, Group: "health:x", Title: "x is failing"}, c.now())
	pass(t, &Sender{Q: st.Q, Channels: []Channel{Discord{URL: url}}, Log: quiet, Now: c.now})
	n := notifications(t, st)[0]
	if n.LastError == nil || strings.Contains(*n.LastError, "secret-token") {
		t.Fatalf("stored error = %v", n.LastError)
	}
}

// One channel down must not make the others repeat themselves.
func TestRetryGoesOnlyToTheChannelsThatFailed(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	ok, down := &recorder{name: "discord"}, &recorder{name: "webhook", fails: 2}
	enqueue(t, st, Event{Kind: KindBroken, Group: "health:x", Title: "x is failing"}, c.now())
	s := &Sender{Q: st.Q, Channels: []Channel{ok, down}, Log: quiet, Now: c.now}
	for range 3 {
		pass(t, s)
		c.add(time.Hour)
	}
	if ok.got != 1 || down.got != 3 {
		t.Fatalf("discord got %d, webhook %d: want 1 and 3", ok.got, down.got)
	}
	if n := notifications(t, st)[0]; n.Outcome == nil || *n.Outcome != "sent" {
		t.Fatalf("got %+v", n)
	}
}

// The error of a channel is stored: cut in the middle of a letter, or holding a
// NUL, PostgreSQL refused it, and the message was sent again at each pass,
// before every other.
func TestAnErrorPostgreSQLCannotHoldIsStillAnAttempt(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	s := &Sender{Q: st.Q, Channels: []Channel{Webhook{URL: srv.URL}}, Log: quiet, Now: c.now}
	for i, b := range []string{"a" + strings.Repeat("é", 200), "a\x00é"} {
		body = b
		enqueue(t, st, Event{Kind: KindBroken, Group: fmt.Sprint("health:", i), Title: "x is failing"}, c.now())
		if err := s.Pass(context.Background()); err != nil {
			t.Fatalf("%.10q: %v", b, err)
		}
		if n := notifications(t, st)[0]; n.Attempts != 1 || n.LastError == nil || !strings.Contains(*n.LastError, "answered 502: aé") {
			t.Fatalf("%.10q: attempts %d, error %v", b, n.Attempts, n.LastError)
		}
	}
}
