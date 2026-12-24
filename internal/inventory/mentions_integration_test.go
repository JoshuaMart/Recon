//go:build integration

package inventory_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// mentions gives an asset the names its certificate, its page and its redirects
// hold, as ingestion and the renders write them.
func (f *fixture) mentions(t *testing.T, key string, cert, page, redirects []string) {
	t.Helper()
	tag, err := f.st.Pool.Exec(context.Background(),
		`UPDATE asset_current SET cert_names = $2, external_hosts = $3, redirect_hosts = $4 WHERE key = $1`, key, cert, page, redirects)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("mentions of %s: %v, %v", key, tag, err)
	}
}

func (f *fixture) declareMentions(t *testing.T) int {
	t.Helper()
	n, err := inventory.DeclareMentions(context.Background(), f.st.Pool, f.st.Q, f.now)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// mentioned lists the hosts a program holds from a certificate or a page.
func (f *fixture) mentioned(t *testing.T, p sqlcgen.Program) []string {
	t.Helper()
	var keys []string
	if err := f.st.Pool.QueryRow(context.Background(), `SELECT COALESCE(array_agg(key ORDER BY key), '{}') FROM asset
		WHERE program_id = $1 AND discovery_source = 'mentioned'`, p.ID).Scan(&keys); err != nil {
		t.Fatal(err)
	}
	return keys
}

// What a certificate or a page names is written by the target: only a host
// under a wildcard and in scope is taken from it, and an exclusion holds.
func TestAHostMentionedUnderAWildcardIsDeclared(t *testing.T) {
	f := setup(t)
	f.open(t, apex)
	f.open(t, excluded)
	f.declare(t, f.writer(apex), "https://www.example.com/")
	f.mentions(t, "www.example.com:443/tcp",
		[]string{"*.example.com", "MAIL.example.com.", "api.example.com", "www.example.com", "evil-example.com", "example.com.evil.org", "not a host.example.com"},
		[]string{"cdn.example.com", "cdn.other.org", "mail.example.com"},
		[]string{"login.example.com"})

	if n := f.declareMentions(t); n != 3 {
		t.Errorf("%d hosts declared, want 3", n)
	}
	want := []string{"cdn.example.com", "login.example.com", "mail.example.com"}
	if got := f.mentioned(t, f.program); !slices.Equal(got, want) {
		t.Fatalf("mentioned = %q, want %q", got, want)
	}
	mail := f.current(t, "mail.example.com")
	if mail.Lifecycle != "candidate" || mail.ScopeStatus != scope.InScope {
		t.Errorf("mail is %s and %s: a name is not evidence that it answers", mail.Lifecycle, mail.ScopeStatus)
	}
	if at := mail.NextResolveAt; at == nil || at.Before(f.now) || at.After(f.now.Add(15*time.Minute)) {
		t.Errorf("mail is due at %v, want within 15 minutes", at)
	}
	var path []map[string]string
	var raw []byte
	if err := f.st.Pool.QueryRow(context.Background(), `SELECT discovery_path FROM asset WHERE key = 'mail.example.com'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &path); err != nil || len(path) != 1 || path[0]["in"] != "certificate" || path[0]["of"] != "www.example.com:443/tcp" {
		t.Errorf("lineage = %s, %v", raw, err)
	}
	if n := f.count(t, `SELECT count(*) FROM asset WHERE key = 'api.example.com'`); n != 0 {
		t.Error("the excluded host was stored")
	}
	f.agree(t, "the mentions")
	if n := f.declareMentions(t); n != 0 {
		t.Errorf("a second pass declared %d hosts, want none", n)
	}
}

// The program is the wildcard's, not that of the page. A pause and a closed
// rule stop it, as they stop everything else.
func TestAMentionGoesToTheProgramOfTheWildcard(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.open(t, apex)
	f.declare(t, f.writer(apex), "https://www.example.com/")
	f.mentions(t, "www.example.com:443/tcp", nil, []string{"shop.other.org"}, nil)

	other := f.newProgram(t, "Other")
	rule, err := scope.OpenRule(ctx, f.st.Q, other.ID, scope.Rule{Kind: scope.Include, Matcher: scope.Apex, Pattern: "other.org"}, "local", nil, f.now)
	if err != nil {
		t.Fatal(err)
	}
	state := func(s string) {
		if err := f.st.Q.SetProgramState(ctx, sqlcgen.SetProgramStateParams{ID: other.ID, State: s, Now: f.now}); err != nil {
			t.Fatal(err)
		}
	}
	state("paused")
	if n := f.declareMentions(t); n != 0 {
		t.Errorf("%d hosts declared in a paused program", n)
	}
	state("active")
	if n := f.declareMentions(t); n != 1 {
		t.Errorf("%d hosts declared, want shop.other.org", n)
	}
	if got := f.mentioned(t, other); !slices.Equal(got, []string{"shop.other.org"}) {
		t.Errorf("mentioned in the wildcard's program = %q", got)
	}
	if got := f.mentioned(t, f.program); len(got) != 0 {
		t.Errorf("mentioned in the page's program = %q", got)
	}

	if _, err := f.st.Q.CloseRule(ctx, sqlcgen.CloseRuleParams{ID: rule.ID, Now: f.now}); err != nil {
		t.Fatal(err)
	}
	f.mentions(t, "www.example.com:443/tcp", nil, []string{"new.other.org"}, nil)
	if n := f.declareMentions(t); n != 0 {
		t.Errorf("%d hosts declared under a closed rule", n)
	}
}

// An old page is not news: an archived asset names nothing any more, and an
// archived host is not brought back by its name alone.
func TestAnArchivedAssetIsLeftToRest(t *testing.T) {
	f := setup(t)
	f.open(t, apex)
	f.declare(t, f.writer(apex), "https://www.example.com/")
	f.declare(t, f.writer(apex), "old.example.com")
	f.mentions(t, "www.example.com:443/tcp", []string{"old.example.com", "mail.example.com"}, nil, nil)
	archive := func(key string) {
		if _, err := f.st.Pool.Exec(context.Background(), `UPDATE asset_current SET lifecycle = 'archived' WHERE key = $1`, key); err != nil {
			t.Fatal(err)
		}
	}
	archive("old.example.com")
	archive("www.example.com:443/tcp")
	if n := f.declareMentions(t); n != 0 {
		t.Errorf("an archived service declared %d hosts", n)
	}
	if got := f.current(t, "old.example.com").Lifecycle; got != "archived" {
		t.Errorf("old = %s, want it left archived", got)
	}
}
