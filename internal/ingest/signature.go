package ingest

import (
	"slices"
	"strings"
)

// Signature is the page a CDN edge serves when the origin behind it is gone:
// the only death signal a fronted target gives. It matches on what the HTTP
// probe reports. Empty fields match anything.
type Signature struct {
	Name     string
	Statuses []int
	Server   string // substring, case-insensitive
	Title    string // substring, case-insensitive
}

// DeadOrigin reports whether an answer is a known dead-origin page. An unknown
// error page matches nothing: it says nothing about the origin.
func DeadOrigin(sigs []Signature, d HTTPData) bool {
	return slices.ContainsFunc(sigs, func(s Signature) bool { return s.matches(d) })
}

func (s Signature) matches(d HTTPData) bool {
	if len(s.Statuses) == 0 && s.Server == "" && s.Title == "" {
		return false // an empty signature would match every answer
	}
	return (len(s.Statuses) == 0 || slices.Contains(s.Statuses, d.StatusCode)) &&
		containsFold(d.Server, s.Server) && containsFold(d.Title, s.Title)
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}
