package ct

import (
	"time"

	"github.com/google/uuid"
)

// admit applies the guards: a name written within the hour is skipped, and
// a program past its hourly ceiling counts the overflow on the apex, once
// per name. The name is remembered only once written, by done.
func (s *Stream) admit(t Target, key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if s.cache.seen(key, now) {
		return false
	}
	if h := now.Truncate(time.Hour); !h.Equal(s.hour) {
		s.hour, s.perHour, s.over = h, map[uuid.UUID]int{}, map[string]struct{}{}
	}
	if s.perHour[t.ProgramID] >= s.MaxPerHour {
		if _, ok := s.over[key]; !ok {
			s.over[key] = struct{}{}
			s.counts.overflow++
			s.apex(t.WildcardID).dropped++
		}
		return false
	}
	s.perHour[t.ProgramID]++
	return true
}

// done records the outcome of an admitted name: written, it is counted and
// remembered; failed, its place under the ceiling is given back so the next
// sighting tries again.
func (s *Stream) done(program uuid.UUID, key string, written bool) {
	if !written {
		s.giveBack(program)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts.matched++
	s.cache.record(key, s.now())
}

// giveBack returns a place under the ceiling. A name the inventory already had
// gives its own back: the ceiling bounds what a program gains, and the renewals
// of a large known perimeter must not keep a new name out.
func (s *Stream) giveBack(program uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.perHour[program]--
}
