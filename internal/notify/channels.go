package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// A Channel delivers a message somewhere.
type Channel interface {
	Name() string
	Send(ctx context.Context, m Message) error
}

var client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: keepMethod}

// keepMethod follows a redirect that asks the same thing elsewhere. One that
// turns a POST into a GET drops the message, and what answers it can say 200:
// it stops there, on a status that is a failure.
func keepMethod(req *http.Request, via []*http.Request) error {
	if req.Method != via[0].Method {
		return http.ErrUseLastResponse
	}
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	return nil
}

func post(ctx context.Context, target string, body any, header func(http.Header)) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(b))
	if err != nil {
		return errors.New("bad channel URL")
	}
	req.Header.Set("Content-Type", "application/json")
	if header != nil {
		header(req.Header)
	}
	res, err := client.Do(req) //nolint:gosec // a URL from the config, not from a request
	if err != nil {
		return stripURL(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(res.Body, 200))
		return fmt.Errorf("answered %d: %s", res.StatusCode, strings.TrimSpace(storable(snippet)))
	}
	return nil
}

// storable is what PostgreSQL takes as a text: a NUL or half a letter, which
// cutting an answer short leaves, would make it refuse the attempt's record.
func storable(b []byte) string {
	return strings.ReplaceAll(strings.ToValidUTF8(string(b), ""), "\x00", "")
}

// stripURL drops the URL net/http puts in its errors: a webhook URL holds its
// token, and the error is logged and stored.
func stripURL(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

// discordLimit is the most characters a Discord message holds.
const discordLimit = 2000

const fence = "```"

// discordText is what a message keeps for its own text: a link leaving less
// room than that, a saved search with a long query, is left out.
const discordText = 300

// discordRoom is what the fences, their line breaks and the link leave to the
// text.
func discordRoom(link string) int { return discordLimit - 2*len(fence) - 2 - len(link) - 1 }

// Discord posts to a Discord webhook.
type Discord struct{ URL string }

// Name names the channel.
func (Discord) Name() string { return "discord" }

// Send posts the message in a code block, so nothing read on a target renders
// as markdown or a link, with Recon's own link after it. Mentions are
// disabled: a title read on a target must not ping anyone.
func (d Discord) Send(ctx context.Context, m Message) error {
	var b strings.Builder
	b.WriteString(m.Title)
	for _, it := range m.Items {
		b.WriteString("\n  " + it)
	}
	if m.More > 0 {
		fmt.Fprintf(&b, "\n  and %d more", m.More)
	}
	// A fence inside would close the block early.
	body := strings.ReplaceAll(b.String(), fence, "'''")
	link := m.Link
	if discordRoom(link) < discordText {
		link = "The link is too long for Discord: open Recon."
	}
	room := discordRoom(link)
	if r := []rune(body); len(r) > room {
		body = string(r[:room-1]) + "…"
	}
	content := fence + "\n" + body + "\n" + fence
	if link != "" {
		content += "\n" + link
	}
	return post(ctx, d.URL, map[string]any{
		"content":          content,
		"allowed_mentions": map[string]any{"parse": []string{}},
	}, nil)
}

// Webhook posts the message as JSON to any URL.
type Webhook struct {
	URL string
	// Header is "Name: value", sent with each call when set.
	Header string
}

// Name names the channel.
func (Webhook) Name() string { return "webhook" }

// Send posts the message's fields.
func (w Webhook) Send(ctx context.Context, m Message) error {
	return post(ctx, w.URL, m, func(h http.Header) {
		if name, value, ok := strings.Cut(w.Header, ":"); ok {
			h.Set(strings.TrimSpace(name), strings.TrimSpace(value))
		}
	})
}
