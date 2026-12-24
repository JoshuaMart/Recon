package ct

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// queueSize is how many matching certificates wait for the writer. The
// reader never waits on the database: past this, a certificate is dropped
// and counted, a gap that reads as one.
const queueSize = 2_000

// handshakeTimeout is how long the feed may take to answer a connection: one
// that accepts and stays silent would otherwise hold the loop for good.
const handshakeTimeout = 30 * time.Second

// maxMessage bounds one message of someone else's feed: the widest seen is
// under 8 kB.
const maxMessage = 1 << 20

// Stream reads the certstream feed and turns matching names into
// candidates. A reader decodes and matches in memory; a writer does the
// database work, so a burst of matches never stops the feed from being read.
type Stream struct {
	Store      *store.Store
	URL        string
	Log        *slog.Logger
	Now        func() time.Time
	MaxPerHour int
	Reload     time.Duration

	// mu guards what the reader and the writer share. It is never held during
	// a query.
	mu        sync.Mutex
	index     Index
	loaded    time.Time
	cache     cache
	hour      time.Time
	perHour   map[uuid.UUID]int
	over      map[string]struct{}
	apexes    map[uuid.UUID]*apexCount
	connected bool
	session   int64
	counts    counts
}

// match is one name to write, for each wildcard it falls under.
type match struct {
	cert    Certificate
	name    string
	targets []Target
}

func (s *Stream) now() time.Time { return s.Now().UTC().Truncate(time.Microsecond) }

// Connected says whether the feed is being read, for the health check.
func (s *Stream) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connected
}

// Loop reads the feed until ctx ends, reconnecting with a backoff, while the
// writer drains the matches.
func (s *Stream) Loop(ctx context.Context) {
	if err := s.Store.Q.EndOpenCTSessions(ctx, s.now()); err != nil {
		s.Log.ErrorContext(ctx, "ct: closing stale sessions", "err", err)
	}
	if err := s.LoadApexes(ctx); err != nil {
		s.Log.ErrorContext(ctx, "ct: loading the apexes", "err", err)
	}
	work := make(chan match, queueSize)
	var writer sync.WaitGroup
	writer.Go(func() { s.write(ctx, work) })
	defer writer.Wait()

	wait := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := s.connect(ctx, work)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			wait = time.Second
		}
		s.Log.WarnContext(ctx, "ct: feed disconnected", "err", err, "retry_in", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, time.Minute)
	}
}

// dial opens the feed. timeout covers the handshake only.
func dial(ctx context.Context, url string, timeout time.Duration) (*websocket.Conn, error) {
	c, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: &http.Client{Timeout: timeout}}) //nolint:bodyclose // the library closes it
	return c, err
}

// connect is one connected period, recorded so a gap reads as a gap. It
// returns why the period ended.
func (s *Stream) connect(ctx context.Context, work chan<- match) error {
	c, err := dial(ctx, s.URL, handshakeTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(maxMessage)
	id, err := s.Store.Q.StartCTSession(ctx, s.now())
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.connected, s.session = true, id
	s.mu.Unlock()
	s.Log.InfoContext(ctx, "ct: feed connected", "url", s.URL)

	err = s.read(ctx, c, work)
	s.mu.Lock()
	s.connected = false
	s.mu.Unlock()
	s.Flush(context.WithoutCancel(ctx))
	s.mu.Lock()
	s.session = 0
	s.mu.Unlock()
	// read only returns on an error: a shutdown is not one worth keeping.
	var msg *string
	if ctx.Err() == nil {
		m := err.Error()
		msg = &m
	}
	end := sqlcgen.EndCTSessionParams{ID: id, Now: s.now(), Error: msg}
	if endErr := s.Store.Q.EndCTSession(context.WithoutCancel(ctx), end); endErr != nil {
		s.Log.ErrorContext(ctx, "ct: ending the session", "err", endErr)
	}
	return err
}

// read decodes and matches, in memory only. A match the writer has no room
// for is dropped and counted.
func (s *Stream) read(ctx context.Context, c *websocket.Conn, work chan<- match) error {
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return err
		}
		cert, err := Parse(b)
		if errors.Is(err, errNotCertificate) {
			continue
		}
		if err != nil {
			s.Log.DebugContext(ctx, "ct: unreadable message", "err", err)
			continue
		}
		s.mu.Lock()
		s.counts.certificates++
		s.mu.Unlock()
		for _, m := range s.matches(cert) {
			select {
			case work <- m:
			default:
				s.mu.Lock()
				s.counts.dropped++
				s.mu.Unlock()
			}
		}
	}
}

// matches lists the names of a certificate to write, and counts what it
// brings per apex: each name once an hour, as the same certificate arrives
// from several logs. Wildcard names are only counted.
func (s *Stream) matches(cert Certificate) []match {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var out []match
	for _, san := range cert.Names {
		name, targets, wildcard := s.index.Match(san)
		if len(targets) == 0 {
			continue
		}
		for _, t := range targets {
			kind := "n|"
			if wildcard {
				kind = "w|"
			}
			if !s.cache.first(kind+t.WildcardID.String()+"|"+name, now) {
				continue
			}
			a := s.apex(t.WildcardID)
			if wildcard {
				a.wildcards++
				a.lastWildcard = &now
			} else {
				a.names++
				a.lastName = &now
			}
		}
		if !wildcard {
			out = append(out, match{cert: cert, name: name, targets: targets})
		}
	}
	return out
}
