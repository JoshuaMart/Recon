package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// The sync reactivates what it archived, and never what the user did.
func TestTheSameStateKeepsWhoArchivedIt(t *testing.T) {
	archived := sqlcgen.Program{Origin: "scopesextractor", Name: "Acme", State: "archived", ArchivedBy: new("sync")}
	got, err := programEdit{State: new("archived")}.apply(archived, time.Now())
	if err != nil || got.ArchivedBy == nil || *got.ArchivedBy != "sync" {
		t.Errorf("archived by %v (%v), want still the sync", got.ArchivedBy, err)
	}
}

// Opening an asset marks it seen, without undoing what was decided about it.
func TestSeenOnlyMovesANewAsset(t *testing.T) {
	now := time.Now()
	for state, want := range map[string]string{"new": "seen", "seen": "seen", "interesting": "interesting", "ignored": "ignored"} {
		tr := sqlcgen.Triage{State: state, Tags: []string{"todo"}, Note: new("look")}
		triageEdit{Seen: true}.apply(&tr, now)
		if tr.State != want || tr.SeenAt == nil || !tr.SeenAt.Equal(now) || len(tr.Tags) != 1 || *tr.Note != "look" {
			t.Errorf("%s, once seen = %+v, want %s and the rest kept", state, tr, want)
		}
	}
}

type downDB struct{}

var errDown = errors.New("connection refused")

func (downDB) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, errDown }

// A database that fails is not a query the language refuses: a 500 with its
// reason in the log, not a 400 showing it.
func TestSavedSearchTellsARefusalFromAFailure(t *testing.T) {
	apply := func(query string) error {
		cur := sqlcgen.SavedSearch{Name: "x", View: "services"}
		return savedSearchBody{Query: &query}.apply(t.Context(), downDB{}, &cur, time.Now())
	}
	if err := apply("title:/admin/"); !errors.Is(err, errDown) {
		t.Errorf("database down = %v, want its own error", err)
	}
	if no, ok := errors.AsType[*refusal](apply("techs:nginx")); !ok || no.code != 400 {
		t.Errorf("an unknown field = %v, want a refusal", no)
	}
}

// A title is written by its target: a spreadsheet must not run it.
func TestCSVCellsAreNotFormulas(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "Admin": "Admin", "1 = 2": "1 = 2",
		`=HYPERLINK("http://evil.test")`: `'=HYPERLINK("http://evil.test")`,
		"+1":                             "'+1", "-1": "'-1", "@SUM(A1)": "'@SUM(A1)", "\t=1": "'\t=1", "\r=1": "'\r=1",
	} {
		if got := cell(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}
