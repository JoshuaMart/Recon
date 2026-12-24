//go:build integration

package search_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JoshuaMart/recon/internal/search"
)

// The version table of the search page, row by row.
func TestVersionTable(t *testing.T) {
	w := setup(t)
	nginx := func(vs ...string) []string {
		var out []string
		for _, v := range vs {
			out = append(out, "nginx-"+strings.ReplaceAll(v, ".", "-")+".v.test")
		}
		return out
	}
	for q, want := range map[string][]string{
		// The rows of the table on the page, on the hosts that carry one version each.
		"tech:nginx@1.24 apex:v.test":         nginx("1.24", "1.24.9"),
		"tech:nginx@1.24.0 apex:v.test":       nil,
		"tech:nginx@<1.25 apex:v.test":        nginx("1.2", "1.9", "1.23.9", "1.24", "1.24.9"),
		"tech:nginx@<=1.24 apex:v.test":       nginx("1.2", "1.9", "1.23.9", "1.24", "1.24.9"),
		"tech:nginx@>1.24 apex:v.test":        nginx("1.25", "1.25.0", "1.25.1", "1.30", "2.0"),
		"tech:nginx@>=1.24 apex:v.test":       nginx("1.24", "1.24.9", "1.25", "1.25.0", "1.25.1", "1.30", "2.0"),
		"tech:wordpress@5.0..6.1 apex:v.test": {"wp-5-0.v.test", "wp-6-1-5.v.test"},
		"tech:php@7,8.0 apex:v.test":          {"php-7-4.v.test", "php-8-0-1.v.test"},
		"tech:jquery@? apex:v.test":           {"jq.v.test"},
		"tech:nginx apex:v.test":              nginx("1.2", "1.9", "1.23.9", "1.24", "1.24.9", "1.25", "1.25.0", "1.25.1", "1.30", "2.0"),
	} {
		got := hosts(w.keys(t, q, ""))
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s\n  got  %v\n  want %v", q, got, want)
		}
	}
	// 1.24.0 matches itself, not 1.24 (the row of the table).
	if got := hosts(w.keys(t, "tech:nginx@1.24.0", "")); !slices.Equal(got, []string{"app.acme.com"}) {
		t.Errorf("@1.24.0 = %v", got)
	}
	// A version is bound to its own technology: PHP 8.1 does not make nginx 8.1.
	if got := w.keys(t, "tech:nginx@8.1", ""); len(got) != 0 {
		t.Errorf("@8.1 on nginx matched %v", got)
	}
}

func TestPageExamples(t *testing.T) {
	w := setup(t)
	for q, want := range map[string][]string{
		"tech:nginx@<1.25 status:2xx port:8080,8443 -cdn:cloudflare": {"app.acme.com:8443/tcp"},
		"tech:wordpress@5.0..6.1 program:acme* first_seen:<7d":       {"www.acme.com:443/tcp"},
		"(status:401 OR status:403) has:favicon -triage:ignored":     {"dev2.acme.com:8080/tcp", "old.foo.io:443/tcp"},
		"port:2375,2376,6443,10250 -state:inactive,archived":         {"docker.acme.com:2375/tcp"},

		"server:nginx*":                 {"app.acme.com:8443/tcp"},
		"title:*admin*":                 {"app.acme.com:8443/tcp"},
		`title:"Sign in"`:               {"www.acme.com:443/tcp"},
		"status:>=500":                  {"eviltarget.com:443/tcp"},
		"status:400..499 program:acme":  {"dev1.acme.com:8080/tcp", "dev2.acme.com:8080/tcp", "docker.acme.com:2375/tcp"},
		`host:/^dev[0-9]+\./`:           {"dev1.acme.com:8080/tcp", "dev2.acme.com:8080/tcp"},
		"has:screenshot":                {"app.acme.com:8443/tcp"},
		"(port:9200 OR port:5601)":      {"es.acme.com:9200/tcp", "kibana.acme.com:5601/tcp"},
		"status:4xx,5xx program:foo":    {"old.foo.io:443/tcp"},
		"apex:acme.com port:8443":       {"app.acme.com:8443/tcp"},
		"apex:target.com":               nil, // eviltarget.com is not under target.com
		"cname:*.cloudflare.net":        nil, // cname lives on hosts, the services view has none
		"header.x-powered-by:PHP*":      {"app.acme.com:8443/tcp"},
		"category:\"Web servers\"":      {"app.acme.com:8443/tcp"},
		"ip:10.0.0.0/8":                 {"app.acme.com:8443/tcp"},
		"favicon:-1293034 program:acme": {"app.acme.com:8443/tcp", "dev1.acme.com:8080/tcp", "dev2.acme.com:8080/tcp"},
		"triage:ignored":                {"dev1.acme.com:8080/tcp"},
		"tech:jenkins@<2.440":           {"jenkins.acme.com:8080/tcp"},
		"port:3306,5432,27017,6379,9200 -state:inactive,archived": {"es.acme.com:9200/tcp"},
		`title:*login*,"*sign in*" first_seen:<7d`:                {"dev2.acme.com:8080/tcp", "www.acme.com:443/tcp"},
		"first_seen:>7d program:acme":                             {"eviltarget.com:443/tcp", "gone.acme.com:6443/tcp", "jenkins.acme.com:8080/tcp"},
	} {
		got := w.keys(t, q, "")
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s\n  got  %v\n  want %v", q, got, want)
		}
	}
	// cname is on the host: only a view that lists hosts sees it.
	if got := w.keys(t, "cname:*.cloudflare.net", search.ViewAssets); !slices.Equal(got, []string{"www.acme.com"}) {
		t.Errorf("cname in the assets view = %v", got)
	}
}

// Every query on the search page parses, prints back to itself, compiles and
// runs: a new example on the page that the language does not accept fails here.
func TestEveryQueryOnThePageRuns(t *testing.T) {
	w := setup(t)
	doc, err := os.ReadFile("../../docs/guide/search.md")
	if err != nil {
		t.Fatal(err)
	}
	// Inline code spans holding field:value, and the lines of the first code block.
	span := regexp.MustCompile("`([^`\n]*[a-z_]+:[^`\n]*)`")
	var queries []string
	for _, m := range span.FindAllStringSubmatch(string(doc), -1) {
		queries = append(queries, m[1])
	}
	block := regexp.MustCompile("(?s)```\n(.*?)```")
	b := block.FindStringSubmatch(string(doc))
	if b == nil {
		t.Fatal("the page has no example block")
	}
	queries = append(queries, strings.Split(strings.TrimSpace(b[1]), "\n")...)
	ran := 0
	for _, q := range queries {
		// Grammar fragments and field names in prose are not queries.
		if strings.Contains(q, "=") || strings.HasPrefix(q, "GET ") || strings.Contains(q, "<name>") || strings.Contains(q, "<value>") ||
			strings.HasPrefix(q, "change:") || q == "has:field" || strings.HasSuffix(q, ":") || strings.HasPrefix(q, "field:") ||
			strings.HasPrefix(q, "tech:name") {
			continue
		}
		n, err := search.Parse(q)
		if err != nil {
			t.Errorf("%q does not parse: %v", q, err)
			continue
		}
		if again, err := search.Parse(n.String()); err != nil || again.String() != n.String() {
			t.Errorf("%q does not print back: %q", q, n.String())
		}
		if _, err := search.Search(context.Background(), w.st.Pool, search.Request{Query: q, Limit: 5, Now: now}); err != nil {
			t.Errorf("%q does not run: %v", q, err)
			continue
		}
		ran++
	}
	if ran < 40 {
		t.Errorf("only %d queries found on the page: the extraction broke", ran)
	}
}

func TestRefusalsNameWhatIsWrong(t *testing.T) {
	w := empty(t)
	for q, want := range map[string]search.QueryError{
		"techs:nginx":              {Kind: "unknown_field", Field: "techs", Suggest: "tech"},
		"has:screenshots":          {Kind: "unknown_field", Field: "has:screenshots", Suggest: "screenshot"},
		"has:everything":           {Kind: "unknown_field", Field: "has:everything"},
		"port:80 nothinglike:this": {Kind: "unknown_field", Field: "nothinglike"},
		"status:abc":               {Kind: "bad_value", Field: "status"},
		"status:zxx":               {Kind: "bad_value", Field: "status"},
		"status:/2../":             {Kind: "bad_value", Field: "status"},
		"state:alive":              {Kind: "bad_value", Field: "state"},
		"state:/a/":                {Kind: "bad_value", Field: "state"},
		"scope:inside":             {Kind: "bad_value", Field: "scope"},
		"title:>5":                 {Kind: "bad_value", Field: "title"},
		"title:1..5":               {Kind: "bad_value", Field: "title"},
		"host:/(/":                 {Kind: "bad_value", Field: "host"},
		"host:/" + strings.Repeat("a", 201) + "/": {Kind: "bad_value", Field: "host"},
		"apex:*.acme.com":                         {Kind: "bad_value", Field: "apex"},
		"ip:10.0.0":                               {Kind: "bad_value", Field: "ip"},
		"first_seen:monday":                       {Kind: "bad_value", Field: "first_seen"},
		"first_seen:1d..7d":                       {Kind: "bad_value", Field: "first_seen"},
		"tech:nginx@latest":                       {Kind: "bad_value", Field: "tech"},
		"tech:nginx@1..latest":                    {Kind: "bad_value", Field: "tech"},
		"tech:nginx@/1/":                          {Kind: "bad_value", Field: "tech"},
		"port:99999999999":                        {Kind: "bad_value", Field: "port"},
		"port:1..99999999999":                     {Kind: "bad_value", Field: "port"},
		"asn:4294967296":                          {Kind: "bad_value", Field: "asn"},
		"title:/a(?i:b)/":                         {Kind: "bad_value", Field: "title"}, // read by Go, not by PostgreSQL
		"-title:/a{300}/ port:80":                 {Kind: "bad_value", Field: "title"},
	} {
		_, err := search.Search(context.Background(), w.st.Pool, search.Request{Query: q, Limit: 5, Now: now})
		qe, ok := errors.AsType[*search.QueryError](err)
		if !ok || qe.Kind != want.Kind || qe.Field != want.Field || qe.Suggest != want.Suggest {
			t.Errorf("%s: %#v, want %+v", q, err, want)
		}
	}
}

// What refuses a search refuses every other read, and the saving of it: past
// this check a bad expression is a fault of ours, or an alert that never works.
func TestEveryReadRefusesTheSame(t *testing.T) {
	w := empty(t)
	ctx := context.Background()
	refused := func(read string, err error, field string) {
		t.Helper()
		if qe, ok := errors.AsType[*search.QueryError](err); !ok || qe.Kind != "bad_value" || qe.Field != field {
			t.Errorf("%s: %v, want a bad value of %s", read, err, field)
		}
	}
	const regex = "title:/a(?i:b)/"
	for field, req := range map[string]search.Request{"view": {View: "everything", Now: now}, "title": {Query: regex, Now: now}} {
		_, err := search.Facets(ctx, w.st.Pool, req)
		refused("facets", err, field)
		refused("validate", search.Validate(ctx, w.st.Pool, req), field)
	}
	_, err := search.Feed(ctx, w.st.Pool, search.FeedRequest{Query: regex, Limit: 1, Now: now})
	refused("feed", err, "title")
	_, err = search.MarkSeen(ctx, w.st.Pool, search.FeedRequest{Query: regex, Now: now})
	refused("mark seen", err, "title")
}

// AS numbers go past what a signed 32 bit integer holds.
func TestLargeASNumbers(t *testing.T) {
	w := empty(t)
	w.host(t, "acme", "large.acme.com", map[string]any{"asn": int64(4200000000)})
	w.host(t, "acme", "small.acme.com", map[string]any{"asn": 13335})
	for _, q := range []string{"asn:4200000000", "asn:>4000000000"} {
		if got := w.keys(t, q, search.ViewAssets); !slices.Equal(got, []string{"large.acme.com"}) {
			t.Errorf("%s = %v", q, got)
		}
	}
}
