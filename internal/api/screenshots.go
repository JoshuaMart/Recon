package api

import (
	"net/http"
	"strings"
	"time"
)

type screenshotView struct {
	ID      int64     `json:"id"`
	URL     string    `json:"url"`
	Thumb   string    `json:"thumbnail_url"`
	Bytes   int32     `json:"bytes"`
	Width   int32     `json:"width"`
	Height  int32     `json:"height"`
	TakenAt time.Time `json:"taken_at"`
}

func (s *server) listScreenshots(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if _, err := s.Store.Q.GetAsset(r.Context(), id); err != nil {
		s.fail(w, r, orNotFound(err, "id"))
		return
	}
	rows, err := s.Store.Q.ListScreenshots(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]screenshotView, 0, len(rows))
	for _, row := range rows {
		out = append(out, screenshotView{
			ID: row.ID, URL: "/api/screenshots/" + row.Key, Thumb: "/api/screenshots/" + row.ThumbKey,
			Bytes: row.Bytes, Width: row.Width, Height: row.Height, TakenAt: row.TakenAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"screenshots": out})
}

func (s *server) getScreenshot(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if s.Storage == nil || !strings.HasSuffix(key, ".jpg") {
		writeError(w, http.StatusNotFound, "not_found", "no such screenshot")
		return
	}
	// Only keys a row names are served: storage is not a file browser.
	known, err := s.Store.Q.ScreenshotKeyInUse(r.Context(), key)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !known {
		writeError(w, http.StatusNotFound, "not_found", "no such screenshot")
		return
	}
	b, err := s.Storage.Get(r.Context(), key)
	if err != nil {
		s.Log.WarnContext(r.Context(), "screenshot not read", "key", key, "err", err)
		writeError(w, http.StatusNotFound, "not_found", "no such screenshot")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// A screenshot of a target's page: never let a browser sniff it into HTML.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	// Content-addressed: a key's bytes never change.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_, _ = w.Write(b) //nolint:gosec // re-encoded JPEG served as image/jpeg with nosniff
}
