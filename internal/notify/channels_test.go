package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// Discord refuses more than 2000 characters, whatever a message holds: a
// saved search's link carries its whole query.
func TestDiscordFitsItsLimit(t *testing.T) {
	var content string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body struct{ Content string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		content = body.Content
	}))
	defer srv.Close()

	long := strings.Repeat("é", 3000)
	for name, m := range map[string]Message{
		"short":             {Title: "x is back", Link: "http://recon.test/"},
		"long title":        {Title: long, Link: "http://recon.test/"},
		"long link":         {Title: "saved search", Link: "http://recon.test/?q=" + strings.Repeat("a", 4000)},
		"link at the limit": {Title: long, Link: "http://recon.test/?q=" + strings.Repeat("a", 1969)},
		"no link":           {Title: long},
	} {
		content = ""
		if err := (Discord{URL: srv.URL}).Send(context.Background(), m); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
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
