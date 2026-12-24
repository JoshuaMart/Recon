package render

import (
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/inventory"
)

// Target is one due render.
type Target struct {
	AssetID   uuid.UUID
	ProgramID uuid.UUID
	Kind      string
	Key       string
	Host      string
	Port      int
	Scheme    string
}

// URL is what the browser opens: the service root, or a declared URL as
// written.
func (t Target) URL() string {
	if t.Kind == inventory.KindURL {
		return t.Key
	}
	scheme := t.Scheme
	if scheme == "" {
		scheme = "https"
		if t.Port == 80 {
			scheme = "http"
		}
	}
	host := t.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if (scheme == "https" && t.Port != 443) || (scheme == "http" && t.Port != 80) {
		host += ":" + strconv.Itoa(t.Port)
	}
	return scheme + "://" + host + "/"
}
