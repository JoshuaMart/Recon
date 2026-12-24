package api

import (
	"maps"
	"net/http"
)

// settings is the config in effect, which the caller hands over without its
// secrets, and the space screenshots take.
func (s *server) settings(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.Q.ScreenshotStorage(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"screenshots": map[string]any{"count": st.Count, "bytes": st.Bytes}}
	maps.Copy(out, s.Settings)
	writeJSON(w, http.StatusOK, out)
}

// listNotifications answers the last notifications and the channels set.
func (s *server) listNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Q.RecentNotifications(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": list(rows), "channels": list(s.Channels)})
}
