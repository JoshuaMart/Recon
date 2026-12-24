package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

type errorBody struct {
	Error  string `json:"error"`
	Detail string `json:"detail"`
}

func writeError(w http.ResponseWriter, code int, kind, detail string) {
	writeJSON(w, code, errorBody{Error: kind, Detail: detail})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// refusal is an answer that says no, returned as an error so that a step can
// refuse without holding the response.
type refusal struct {
	code         int
	kind, detail string
}

func (e *refusal) Error() string { return e.kind + ": " + e.detail }

func refuse(code int, kind, detail string) error { return &refusal{code, kind, detail} }

func badField(detail string) error { return refuse(http.StatusBadRequest, "bad_field", detail) }

// orNotFound turns a query's missing row into a 404 on what was asked.
func orNotFound(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(http.StatusNotFound, "not_found", what+" not found")
	}
	return err
}

// fail answers an error: a refusal as it says, anything else as a 500 whose
// reason is only in the log.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if no, ok := errors.AsType[*refusal](err); ok {
		writeError(w, no.code, no.kind, no.detail)
		return
	}
	s.Log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "see the server log")
}

// readJSON decodes a bounded body and refuses unknown fields, so a typo is an
// error rather than a silent no-op.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "bad_body", err.Error())
		return false
	}
	return true
}

// pathID reads an identifier from the path. A malformed one answers 404 like
// an unknown one.
func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", name+" not found")
		return uuid.UUID{}, false
	}
	return id, true
}

// optionalID reads an identifier used as a filter, nil when it is not given.
func optionalID(name, v string) (*uuid.UUID, error) {
	if v == "" {
		return nil, nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return nil, badField(name + " is not an id")
	}
	return &id, nil
}

// inTx runs fn in a transaction and answers with the status and body it
// returns. An error rolls everything back. It reports whether fn's writes are
// committed, for what must only happen after them.
func (s *server) inTx(w http.ResponseWriter, r *http.Request, fn func(*sqlcgen.Queries) (int, any, error)) bool {
	tx, err := s.Store.Pool.Begin(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	code, v, err := fn(s.Store.Q.WithTx(tx))
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	writeJSON(w, code, v)
	return true
}

// raw passes a jsonb column through: a []byte would come out in base64.
func raw(b []byte) json.RawMessage {
	if len(b) == 0 {
		return nil
	}
	return b
}

// list is rows, or an empty list rather than null when there is none.
func list[T any](rows []T) []T {
	if rows == nil {
		return []T{}
	}
	return rows
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

func or(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}
