package notify

import (
	"strings"
	"testing"

	"github.com/JoshuaMart/recon/internal/search"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// The title counts everything, the list holds part of it, and the text says so.
func TestComposeCountsWhatItDoesNotList(t *testing.T) {
	for want, n := range map[string]sqlcgen.Notification{
		`saved search "Jenkins": 1 new match`:                  {Kind: KindSavedSearch, Title: "Jenkins", Total: 1, Items: []string{"a"}},
		`saved search "Jenkins": 12 new matches`:               {Kind: KindSavedSearch, Title: "Jenkins", Total: 12, Items: []string{"a", "b"}},
		"Acme: a service is live on a name from a certificate": {Kind: KindCTLive, Title: "Acme", Total: 1, Items: []string{"a"}},
		"Acme: 2 services are live on names from certificates": {Kind: KindCTLive, Title: "Acme", Total: 2, Items: []string{"a", "b"}},
		"FastRecon is failing: unreachable":                    {Kind: KindBroken, Title: "FastRecon is failing: unreachable"},
	} {
		if got := Compose(n).Title; got != want {
			t.Errorf("title = %q, want %q", got, want)
		}
	}
	link := "http://recon.test/"
	m := Compose(sqlcgen.Notification{Kind: KindReconFinished, Title: "done", Total: 12, Items: []string{"a", "b"}, Link: &link})
	if want := "[recon] done\n        a\n        b\n        and 10 more\n        http://recon.test/"; m.More != 10 || m.Text != want {
		t.Errorf("more %d, text %q, want %q", m.More, m.Text, want)
	}
}

func TestLabelNamesTheAsset(t *testing.T) {
	status, title, long := int32(200), "Sign in", strings.Repeat("é", 61)
	for want, got := range map[string]string{
		"a.test":                      Label("a.test", nil, nil),
		"a.test:8080 · 200 · Sign in": Label("a.test:8080/tcp", &status, &title),
		"a.test · " + strings.Repeat("é", 59) + "…": Label("a.test", nil, &long),
	} {
		if got != want {
			t.Errorf("label = %q, want %q", got, want)
		}
	}
}

// The link of an alert opens what it watches, in the view it watches.
func TestSearchLinkOpensTheSearch(t *testing.T) {
	ev := &Evaluator{PublicURL: "http://recon.test/"}
	for want, s := range map[string]sqlcgen.SavedSearch{
		"http://recon.test/": {View: search.ViewServices},
		"http://recon.test/?q=title%3A%22a+b%22&view=hosts": {Query: `title:"a b"`, View: search.ViewHosts},
	} {
		if got := ev.searchLink(s); got != want {
			t.Errorf("link = %s, want %s", got, want)
		}
	}
}

func TestCountSeparatesThousands(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1204: "1\u2009204", 1234567: "1\u2009234\u2009567"} {
		if got := Count(n); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}
