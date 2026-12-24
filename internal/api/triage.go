package api

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

var triageStates = []string{"new", "seen", "interesting", "ignored"}

type triageEdit struct {
	State *string   `json:"state"`
	Tags  *[]string `json:"tags"`
	Note  *string   `json:"note"`
	Seen  bool      `json:"seen"`
}

// apply merges the edit into t. Seen is what opening the asset does.
func (e triageEdit) apply(t *sqlcgen.Triage, now time.Time) {
	if e.State != nil {
		t.State = *e.State
	}
	if e.Tags != nil {
		t.Tags = cleanTags(*e.Tags)
	}
	if e.Note != nil {
		t.Note = e.Note
	}
	if e.Seen {
		t.SeenAt = &now
		if t.State == "new" {
			t.State = "seen"
		}
	}
}

// cleanTags lowers and trims tags, and drops the empty and repeated ones.
func cleanTags(in []string) []string {
	tags := []string{}
	for _, t := range in {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	return tags
}

func (s *server) patchTriage(w http.ResponseWriter, r *http.Request) {
	var body triageEdit
	if !readJSON(w, r, &body) {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if body.State != nil && !slices.Contains(triageStates, *body.State) {
		writeError(w, http.StatusBadRequest, "bad_field", "state is new, seen, interesting or ignored")
		return
	}
	// One transaction with the row locked: two edits in flight (marking seen
	// while a tag is added) apply one after the other instead of one erasing
	// the other.
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		ctx := r.Context()
		if _, err := q.GetAsset(ctx, id); err != nil {
			return 0, nil, orNotFound(err, "id")
		}
		if err := q.EnsureTriage(ctx, id); err != nil {
			return 0, nil, err
		}
		t, err := q.LockTriage(ctx, id)
		if err != nil {
			return 0, nil, err
		}
		body.apply(&t, s.now())
		row, err := q.PutTriage(ctx, sqlcgen.PutTriageParams{AssetID: id, State: t.State, Tags: t.Tags, Note: t.Note, SeenAt: t.SeenAt})
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, row, nil
	})
}
