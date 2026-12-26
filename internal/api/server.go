// Package api serves the HTTP API.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/render"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/store"
)

// Pinger is what the health route needs from the database.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps is what the routes need.
type Deps struct {
	Log   *slog.Logger
	DB    Pinger
	Store *store.Store
	Auth  *Auth
	// Sync is nil when no ScopesExtractor is configured.
	Sync            Syncer
	DefaultAutoScan string
	Now             func() time.Time
	// Storage serves screenshots; Render reports the dispatcher, nil when no
	// browser is configured.
	Storage fingerprint.Storage
	Render  func() render.Status
	// Verification says whether probe now can do anything.
	Verification bool
	// Settings is the config in effect without its secrets, and where it comes
	// from, for the settings page.
	Settings map[string]any
	// UI serves the interface on every path the API does not own; nil serves none.
	UI http.Handler
	// Evaluate asks for a saved search evaluation soon; nil does nothing.
	Evaluate func()
	// Channels names the notification channels set, for the settings page.
	Channels []string
	// CT says whether the certificate feed is being read; nil when it is off.
	CT func() bool
	// RunJobs and RunTokens serve the routes a remote job calls, whatever the
	// runner: a job started before a switch back to serve still delivers.
	RunJobs   Jobs
	RunTokens *runs.Tokens
}

type server struct{ Deps }

// now is truncated as PostgreSQL stores it, so that an answer built from it
// equals the row read back.
func (s *server) now() time.Time { return s.Now().UTC().Truncate(time.Microsecond) }

// Handler builds the route table.
func Handler(d Deps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	s := &server{d}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	if d.RunJobs != nil && d.RunTokens != nil {
		// Outside /api: a job holds a run token, never the API key.
		mux.HandleFunc("GET /runs/{id}/targets", s.runTargets)
		mux.HandleFunc("POST /runs/{id}/report", s.runReport)
	}

	if d.Auth != nil {
		mux.HandleFunc("POST /api/session", d.Auth.Login)
		mux.HandleFunc("DELETE /api/session", d.Auth.Logout)
		authed := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, d.Auth.Require(h)) }
		authed("GET /api/programs", s.listPrograms)
		authed("POST /api/programs", s.createProgram)
		authed("GET /api/programs/{id}", s.getProgram)
		authed("PATCH /api/programs/{id}", s.patchProgram)
		authed("POST /api/programs/{id}/rules", s.openRule)
		authed("POST /api/programs/{id}/assets", s.declareAssets)
		authed("PATCH /api/programs/{id}/rules/{rule}", s.patchRule)
		authed("GET /api/wildcards", s.listWildcards)
		authed("PATCH /api/wildcards/{id}", s.patchWildcard)
		authed("POST /api/wildcards/{id}/recon", s.reconWildcard)
		authed("POST /api/wildcards/recon", s.reconOldest)
		authed("GET /api/runs", s.listRuns)
		authed("GET /api/runs/{id}", s.getRun)
		authed("GET /api/search", s.search)
		authed("GET /api/search/facets", s.searchFacets)
		authed("GET /api/search/fields", s.searchFields)
		authed("GET /api/search/export", s.searchExport)
		authed("GET /api/search/export/count", s.searchExportCount)
		authed("GET /api/assets/{id}", s.getAsset)
		authed("GET /api/assets/{id}/changes", s.assetChanges)
		authed("PATCH /api/assets/{id}/triage", s.patchTriage)
		authed("POST /api/assets/{id}/render", s.renderAsset)
		authed("GET /api/assets/{id}/screenshots", s.listScreenshots)
		authed("GET /api/screenshots/{key}", s.getScreenshot)
		authed("POST /api/sync", s.runSync)
		authed("POST /api/assets/{id}/probe", s.probeAsset)
		authed("GET /api/changes", s.listChanges)
		authed("GET /api/changes/unseen", s.unseenChanges)
		authed("POST /api/changes/seen", s.markChangesSeen)
		authed("GET /api/notifications", s.listNotifications)
		authed("GET /api/saved-searches", s.listSavedSearches)
		authed("POST /api/saved-searches", s.createSavedSearch)
		authed("PATCH /api/saved-searches/{id}", s.patchSavedSearch)
		authed("DELETE /api/saved-searches/{id}", s.deleteSavedSearch)
		authed("GET /api/settings", s.settings)
		authed("GET /api/activity", s.activity)
	}
	// An unknown API path is a JSON 404, never the interface's page.
	if d.Auth != nil || d.UI != nil {
		var notFound http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "no such route")
		})
		if d.Auth != nil {
			notFound = d.Auth.Require(notFound)
		}
		mux.Handle("/api/", notFound)
	}
	if d.UI != nil {
		mux.Handle("/", d.UI)
	}
	return logRequests(d.Log, mux)
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.LogAttrs(r.Context(), slog.LevelDebug, "http",
			slog.String("method", r.Method), slog.String("path", r.URL.Path),
			slog.Int("status", rec.code), slog.Duration("took", time.Since(start)))
	})
}
