//go:build integration

package ct

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// feedServer is a certstream on localhost: each connection is given to serve,
// with its number from 1, and closed when serve returns.
func feedServer(t *testing.T, serve func(ctx context.Context, c *websocket.Conn, n int)) string {
	t.Helper()
	conns := make(chan int, 1)
	conns <- 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		n := <-conns + 1
		conns <- n
		// Reading answers the client's close; the feed is never written to.
		serve(c.CloseRead(r.Context()), c, n)
		_ = c.Close(websocket.StatusGoingAway, "feed restarting")
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func update(names ...string) string {
	return fmt.Sprintf(`{"message_type":"certificate_update","data":{"leaf_cert":{"all_domains":["%s"]},"seen":1790942400}}`,
		strings.Join(names, `","`))
}

func send(ctx context.Context, t *testing.T, c *websocket.Conn, messages ...string) {
	t.Helper()
	for _, m := range messages {
		if err := c.Write(ctx, websocket.MessageText, []byte(m)); err != nil {
			t.Errorf("sending: %v", err)
		}
	}
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

// run starts the loop. stop ends it, and returns once it did.
func (f *feed) run(t *testing.T) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); f.Loop(ctx) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

// created is how many candidates the writer counted since the last flush.
func (f *feed) created() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts.created
}

func (f *feed) sessions(t *testing.T) []sqlcgen.CtSession {
	t.Helper()
	rows, err := f.st.Pool.Query(context.Background(), `SELECT id, connected_at, disconnected_at, error, certificates, matched, created, dropped
		FROM ct_session ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []sqlcgen.CtSession
	for rows.Next() {
		var s sqlcgen.CtSession
		if err := rows.Scan(&s.ID, &s.ConnectedAt, &s.DisconnectedAt, &s.Error, &s.Certificates, &s.Matched, &s.Created, &s.Dropped); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	return out
}

// What the feed sends besides certificates, or badly, does not stop it, and a
// shutdown writes what was counted.
func TestTheLoopTurnsTheFeedIntoCandidates(t *testing.T) {
	f := newFeed(t, 10)
	f.URL = feedServer(t, func(ctx context.Context, c *websocket.Conn, _ int) {
		send(ctx, t, c, `{"message_type":"heartbeat"}`, `{"message_type":`, update("www.other.org"), update("staging.example.com"))
		<-ctx.Done()
	})
	stop := f.run(t)
	eventually(t, "the candidate", func() bool { return f.created() == 1 })
	if !f.host(t, "staging.example.com").lane {
		t.Error("the name is not in the lane")
	}
	if !f.Connected() {
		t.Error("a feed being read is not called connected")
	}
	stop()
	if f.Connected() {
		t.Error("still called connected once stopped")
	}
	ss := f.sessions(t)
	if len(ss) != 1 {
		t.Fatalf("%d sessions, want 1", len(ss))
	}
	if s := ss[0]; s.Certificates != 2 || s.Matched != 1 || s.Created != 1 || s.DisconnectedAt == nil || s.Error != nil {
		t.Errorf("session = %+v (error %v), want 2 certificates, 1 matched and created, ended without an error", s, s.Error)
	}
}

// Each connected period is a session: a gap in the feed reads as a gap, the
// one left by a crash included.
func TestTheLoopReconnects(t *testing.T) {
	f := newFeed(t, 10)
	f.exec(t, `INSERT INTO ct_session (connected_at) VALUES ($1)`, f.clock.now().Add(-time.Hour))
	f.URL = feedServer(t, func(ctx context.Context, c *websocket.Conn, n int) {
		if n == 1 {
			return
		}
		send(ctx, t, c, update("staging.example.com"))
		<-ctx.Done()
	})
	f.run(t)
	eventually(t, "a candidate from the second connection", func() bool { return f.created() == 1 })
	ss := f.sessions(t)
	if len(ss) != 3 {
		t.Fatalf("%d sessions, want the stale one and two connections", len(ss))
	}
	if s := ss[0]; s.DisconnectedAt == nil || s.Error == nil || *s.Error != "the process stopped" {
		t.Errorf("the session a crash left open = %+v", s)
	}
	if s := ss[1]; s.DisconnectedAt == nil || s.Error == nil || !strings.Contains(*s.Error, "feed restarting") {
		t.Errorf("the connection the feed closed = %+v, want its reason", s)
	}
	if s := ss[2]; s.DisconnectedAt != nil || !f.Connected() {
		t.Errorf("the open connection = %+v, connected %v", s, f.Connected())
	}
}

// The feed carries every public certificate: a writer that is behind loses
// matches, never the feed.
func TestAMatchTheWriterHasNoRoomForIsDropped(t *testing.T) {
	f := newFeed(t, 10)
	f.URL = feedServer(t, func(ctx context.Context, c *websocket.Conn, _ int) {
		send(ctx, t, c, update("a.example.com"), update("b.example.com"), update("c.example.com"), update("www.other.org"))
	})
	// Room for one, and nobody to take it.
	work := make(chan match, 1)
	done := make(chan error, 1)
	go func() { done <- f.connect(context.Background(), work) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("connect returned no reason")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the reader waits for the writer")
	}
	if s := f.sessions(t)[0]; s.Certificates != 4 || s.Dropped != 2 || len(work) != 1 {
		t.Errorf("session = %d certificates, %d dropped, %d queued; want 4, 2, 1", s.Certificates, s.Dropped, len(work))
	}
}

// The library's own limit is 32 kB, which a certificate of many names passes:
// it would cut the feed each time.
func TestAMessageIsReadUpToTheLimit(t *testing.T) {
	f := newFeed(t, 10)
	wide := func(size int) string { return update(strings.Repeat("x", size)) }
	f.URL = feedServer(t, func(ctx context.Context, c *websocket.Conn, _ int) {
		send(ctx, t, c, wide(maxMessage/4))
		// The client hangs up on this one: the write may fail.
		_ = c.Write(ctx, websocket.MessageText, []byte(wide(maxMessage)))
		<-ctx.Done()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := f.connect(ctx, make(chan match, 1)); err == nil || ctx.Err() != nil {
		t.Fatalf("connect = %v, %v: a message over the limit was taken", err, ctx.Err())
	}
	if s := f.sessions(t)[0]; s.Certificates != 1 || s.Error == nil {
		t.Errorf("session = %d certificates, error %v; want the first message alone, and why it ended", s.Certificates, s.Error)
	}
}
