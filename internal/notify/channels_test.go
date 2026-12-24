package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

// receive answers a channel's posts, and returns the last body and header it
// took.
func receive(t *testing.T) (url string, last func() (string, http.Header)) {
	t.Helper()
	var body []byte
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		header = r.Header
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() (string, http.Header) { return string(body), header }
}

// A title is read on a target: it must not ping anyone, nor leave the block that
// keeps it from rendering. The link is Recon's own.
func TestDiscordKeepsHostileTextInItsBlock(t *testing.T) {
	url, last := receive(t)
	m := Message{Title: "saved search", Items: []string{"a.test · ```[x](http://evil.test) @everyone", "b.test"}, More: 3, Link: "http://recon.test/"}
	if err := (Discord{URL: url}).Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	want := `{"allowed_mentions":{"parse":[]},"content":"` + fence + `\nsaved search\n  a.test · '''[x](http://evil.test) @everyone\n  b.test\n  and 3 more\n` +
		fence + `\nhttp://recon.test/"}`
	if got, _ := last(); got != want {
		t.Errorf("sent %s\nwant %s", got, want)
	}
}

// The webhook's fields are read by someone else's code, and its header is what
// lets the message in.
func TestWebhookSendsTheMessageAndItsHeader(t *testing.T) {
	url, last := receive(t)
	m := Message{Kind: KindSavedSearch, Title: "t", Items: []string{"a"}, More: 2, Link: "l", Text: "x"}
	if err := (Webhook{URL: url, Header: "Authorization: Bearer a:b"}).Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	got, header := last()
	if want := `{"kind":"saved_search","title":"t","items":["a"],"more":2,"link":"l","text":"x"}`; got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
	if auth, kind := header.Get("Authorization"), header.Get("Content-Type"); auth != "Bearer a:b" || kind != "application/json" {
		t.Errorf("authorization %q, content type %q", auth, kind)
	}
}

// Discord refuses more than 2000 characters, whatever a message holds: a
// saved search's link carries its whole query.
func TestDiscordFitsItsLimit(t *testing.T) {
	url, last := receive(t)
	long := strings.Repeat("é", 3000)
	for name, m := range map[string]Message{
		"short":             {Title: "x is back", Link: "http://recon.test/"},
		"long title":        {Title: long, Link: "http://recon.test/"},
		"long link":         {Title: "saved search", Link: "http://recon.test/?q=" + strings.Repeat("a", 4000)},
		"link at the limit": {Title: long, Link: "http://recon.test/?q=" + strings.Repeat("a", 1969)},
		"no link":           {Title: long},
	} {
		if err := (Discord{URL: url}).Send(context.Background(), m); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, _ := last()
		var body struct{ Content string }
		if err := json.Unmarshal([]byte(got), &body); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		content := body.Content
		if n := utf8.RuneCountInString(content); n == 0 || n > discordLimit {
			t.Errorf("%s: %d characters", name, n)
		}
		if strings.Count(content, fence) != 2 {
			t.Errorf("%s: the block is not closed: %q", name, content)
		}
		if len(m.Link) < 100 && !strings.HasSuffix(content, m.Link) {
			t.Errorf("%s: the link was lost", name)
		}
	}
}

// A redirect that turns the POST into a GET drops the message and can still
// answer 200: it is a failure, not a delivery.
func TestARedirectThatDropsTheMessageIsAFailure(t *testing.T) {
	var got atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hook", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/kept", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hook", http.StatusPermanentRedirect)
	})
	mux.HandleFunc("/hook", func(_ http.ResponseWriter, r *http.Request) {
		var m Message
		if r.Method == http.MethodPost && json.NewDecoder(r.Body).Decode(&m) == nil && m.Title == "x is back" {
			got.Add(1)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	m := Message{Title: "x is back"}
	if err := (Webhook{URL: srv.URL + "/moved"}).Send(context.Background(), m); err == nil || got.Load() != 0 {
		t.Errorf("a 301 answered %v, received %d", err, got.Load())
	}
	if err := (Webhook{URL: srv.URL + "/kept"}).Send(context.Background(), m); err != nil || got.Load() != 1 {
		t.Errorf("a 308 keeps the message: %v, received %d", err, got.Load())
	}
}
