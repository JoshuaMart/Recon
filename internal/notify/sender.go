package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// backoff is the wait after each failed attempt; past its end the
// notification is given up.
var backoff = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute}

// Sender delivers the notifications that are due.
type Sender struct {
	Q        *sqlcgen.Queries
	Channels []Channel
	Log      *slog.Logger
	Now      func() time.Time
	Tick     time.Duration
}

func (s *Sender) now() time.Time { return s.Now().UTC().Truncate(time.Microsecond) }

// Loop sends until ctx ends.
func (s *Sender) Loop(ctx context.Context) {
	t := time.NewTicker(s.Tick)
	defer t.Stop()
	for {
		if err := s.Pass(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "notification pass", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// maxPerPass bounds a burst: channels limit how often they are called.
const maxPerPass = 20

// Pass sends what is due, one at a time.
func (s *Sender) Pass(ctx context.Context) error {
	for range maxPerPass {
		n, err := s.Q.ClaimNotification(ctx, s.now())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.send(ctx, n); err != nil {
			return err
		}
	}
	return nil
}

// send makes one attempt at a claimed notification and records it. What is returned is
// a failure to record: one that failed to leave waits its backoff, and is kept
// with its last error once every attempt has failed.
func (s *Sender) send(ctx context.Context, n sqlcgen.Notification) error {
	if len(s.Channels) == 0 {
		return s.close(ctx, n, "no_channel", nil)
	}
	failed, err := s.deliver(ctx, n)
	switch {
	case err != nil:
		return err
	case failed == nil:
		return s.close(ctx, n, "sent", nil)
	}
	msg := failed.Error()
	s.Log.WarnContext(ctx, "notification not delivered", "id", n.ID, "attempt", n.Attempts, "err", msg)
	if int(n.Attempts) > len(backoff) {
		return s.close(ctx, n, "failed", &msg)
	}
	return s.Q.NotificationRetry(ctx, sqlcgen.NotificationRetryParams{ID: n.ID, Due: s.now().Add(backoff[n.Attempts-1]), Error: &msg})
}

// deliver hands the message to the channels that do not have it yet. failed
// joins what the channels answered, err is a delivery that was not recorded.
func (s *Sender) deliver(ctx context.Context, n sqlcgen.Notification) (failed, err error) {
	m := Compose(n)
	for _, c := range s.Channels {
		if slices.Contains(n.Delivered, c.Name()) {
			continue
		}
		if err := c.Send(ctx, m); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", c.Name(), err))
			continue
		}
		// Recorded even when stopping, or the next start would send it again.
		if err := s.Q.NotificationDelivered(context.WithoutCancel(ctx), sqlcgen.NotificationDeliveredParams{ID: n.ID, Channel: c.Name()}); err != nil {
			return failed, err
		}
	}
	return failed, nil
}

func (s *Sender) close(ctx context.Context, n sqlcgen.Notification, outcome string, failure *string) error {
	return s.Q.NotificationSent(ctx, sqlcgen.NotificationSentParams{ID: n.ID, Outcome: &outcome, Now: s.now(), Error: failure})
}
