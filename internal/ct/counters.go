package ct

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// counts is what the feed brought since the last flush.
type counts struct{ certificates, matched, created, revived, overflow, dropped int64 }

// apexCount is what the feed brought under one watched wildcard since the
// last flush.
type apexCount struct {
	names, wildcards, dropped int64
	lastName, lastWildcard    *time.Time
}

// apex returns the counter of a wildcard. The caller holds the lock.
func (s *Stream) apex(id uuid.UUID) *apexCount {
	if s.apexes == nil {
		s.apexes = map[uuid.UUID]*apexCount{}
	}
	a := s.apexes[id]
	if a == nil {
		a = &apexCount{}
		s.apexes[id] = a
	}
	return a
}

// Flush writes the counters: the session's, and each apex's.
func (s *Stream) Flush(ctx context.Context) {
	s.mu.Lock()
	c, apexes, session := s.counts, s.apexes, s.session
	s.counts, s.apexes = counts{}, nil
	s.mu.Unlock()
	for id, a := range apexes {
		if err := s.Store.Q.CountCTApex(ctx, sqlcgen.CountCTApexParams{
			WildcardID: id, Names: a.names, WildcardCerts: a.wildcards, Dropped: a.dropped,
			LastNameAt: a.lastName, LastWildcardAt: a.lastWildcard,
		}); err != nil {
			s.Log.ErrorContext(ctx, "ct: counting an apex", "err", err)
		}
	}
	if session == 0 {
		return
	}
	if err := s.Store.Q.CountCTSession(ctx, sqlcgen.CountCTSessionParams{
		ID: session, Certificates: c.certificates, Matched: c.matched, Created: c.created,
		Revived: c.revived, Overflow: c.overflow, Dropped: c.dropped,
	}); err != nil {
		s.Log.ErrorContext(ctx, "ct: counting the session", "err", err)
	}
}
