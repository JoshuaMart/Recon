package inventory

import (
	"context"
	"strings"

	"github.com/JoshuaMart/recon/internal/canon"
	"github.com/JoshuaMart/recon/internal/lifecycle"
)

// Declared is what declaring one entry did.
type Declared struct {
	Entry   string `json:"entry"`
	Kind    string `json:"kind,omitempty"`
	Key     string `json:"key,omitempty"`
	Created bool   `json:"created"`
	Scope   string `json:"scope,omitempty"`
	Error   string `json:"error,omitempty"`
	// HostKey is the host the entry sits on, when it is a name.
	HostKey string `json:"-"`
}

// Declare puts a host or a URL in the inventory without observing it: a host
// becomes an fqdn or ip asset, a URL its host, its service and itself. Every
// declared asset starts as a candidate, since nothing has answered yet.
func (w *Writer) Declare(ctx context.Context, entry, source string) (Declared, error) {
	out := Declared{Entry: entry}
	e := strings.TrimSpace(entry)
	if strings.Contains(e, "://") {
		return w.declareURL(ctx, out, e, source)
	}
	host, err := canonicalHost(e)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	kind, key := HostAsset(host)
	wr, err := w.Upsert(ctx, Asset{
		Kind: kind, Key: key, Host: key, Source: source,
		Path: []map[string]any{{"step": "declared", "source": source}}, Lifecycle: lifecycle.Candidate,
	})
	if err != nil {
		return out, err
	}
	out.Kind, out.Key, out.Created, out.Scope = kind, key, wr.New, wr.Scope
	if kind == KindFQDN {
		out.HostKey = key
	}
	return out, nil
}

// declareURL declares the URL's host, its service and the URL itself.
func (w *Writer) declareURL(ctx context.Context, out Declared, e, source string) (Declared, error) {
	u, err := canon.URL(e)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	scheme, host, port, err := canon.Endpoint(u)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	path := []map[string]any{{"step": "declared", "source": source, "url": u}}

	kind, key := HostAsset(host)
	h, err := w.Upsert(ctx, Asset{
		Kind: kind, Key: key, Host: key,
		Source: source, Path: path, Lifecycle: lifecycle.Candidate,
	})
	if err != nil {
		return out, err
	}
	svc, err := w.Upsert(ctx, Asset{
		Kind: KindService, Key: ServiceKey(key, port), Host: key, Port: port, Scheme: scheme,
		Parent: &h.ID, Source: source, Path: path, Lifecycle: lifecycle.Candidate,
	})
	if err != nil {
		return out, err
	}
	wr, err := w.Upsert(ctx, Asset{
		Kind: KindURL, Key: u, Host: key, Port: port, Scheme: scheme,
		Parent: &svc.ID, Source: source, Path: path, Lifecycle: lifecycle.Candidate,
	})
	if err != nil {
		return out, err
	}
	out.Kind, out.Key, out.Created, out.Scope = KindURL, u, wr.New, wr.Scope
	if kind == KindFQDN {
		out.HostKey = key
	}
	return out, nil
}

// canonicalHost reads a name or a single address.
func canonicalHost(s string) (string, error) {
	if p, err := canon.Prefix(s); err == nil && p.IsSingleIP() {
		return p.Addr().String(), nil
	}
	return canon.FQDN(s)
}
