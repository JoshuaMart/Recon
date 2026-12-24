//go:build integration

package notify

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock               { return &clock{time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)} }

// pass runs one pass of a loop.
func pass(t *testing.T, loop interface{ Pass(context.Context) error }) {
	t.Helper()
	if err := loop.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func notifications(t *testing.T, st *store.Store) []sqlcgen.Notification {
	t.Helper()
	rows, err := st.Q.RecentNotifications(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func program(t *testing.T, st *store.Store) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := st.Pool.QueryRow(context.Background(),
		`INSERT INTO program (origin, name, created_at, updated_at) VALUES ('manual', 'Acme', now(), now()) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func host(t *testing.T, st *store.Store, pid uuid.UUID, name string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := st.Pool.QueryRow(ctx, `INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		VALUES ($1, 'fqdn', $2, $2, 'manual', 'in_scope', now(), now()) RETURNING id`, pid, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, first_seen, last_seen, lifecycle_since)
		VALUES ($1, $2, 'fqdn', $3, $3, 'in_scope', 'active', now(), now(), now())`, id, pid, name); err != nil {
		t.Fatal(err)
	}
	return id
}

func enqueue(t *testing.T, st *store.Store, e Event, now time.Time) {
	t.Helper()
	if err := Enqueue(context.Background(), st.Q, e, now); err != nil {
		t.Fatal(err)
	}
}

// recorder is a channel that fails its first messages, then takes them.
type recorder struct {
	name  string
	fails int
	got   int
}

func (r *recorder) Name() string { return r.name }
func (r *recorder) Send(context.Context, Message) error {
	r.got++
	if r.fails > 0 {
		r.fails--
		return errBoom
	}
	return nil
}

var errBoom = errors.New("boom")
