package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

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
