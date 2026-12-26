package runs

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// request is what a claimed run asks FastRecon. The rules are read now, not
// when the run was queued: an exclusion added meanwhile is sent, and a recon
// whose rule was closed does not start.
func (s *Scheduler) request(ctx context.Context, r sqlcgen.Run) (Request, error) {
	req := Request{Targets: r.Targets, Stages: r.Stage, Ports: joinPorts(s.Ports), Timeout: s.Timeout.String()}
	if r.Kind == kindRecon {
		w, err := s.Store.Q.GetWildcard(ctx, *r.WildcardID)
		if err != nil {
			return Request{}, err
		}
		if !w.RuleInForce {
			return Request{}, errors.New("the wildcard's rule was closed while the run was queued")
		}
		req.Domain = w.Apex
	}
	rules, err := s.Store.Q.ListOpenRules(ctx, r.ProgramID)
	if err != nil {
		return Request{}, err
	}
	req.Exclude = exclusions(rules)
	req.FirstPorts, err = s.firstPorts(ctx, r)
	return req, err
}

// firstPorts are the ports that decide whether an address gets the others: the
// configured ones, and those its targets were found open on. Without these, a
// service that listens on 9443 alone would never be measured again.
//
// FastRecon takes one list for the run, so a silent target is asked for the
// known ports of the others too: a handful at most.
func (s *Scheduler) firstPorts(ctx context.Context, r sqlcgen.Run) (string, error) {
	first := slices.Clone(s.FirstPorts)
	if len(first) > 0 && r.Stage == "full" && len(r.Targets) > 0 {
		known, err := s.Store.Q.KnownPorts(ctx, sqlcgen.KnownPortsParams{ProgramID: r.ProgramID, Hosts: r.Targets})
		if err != nil {
			return "", err
		}
		for _, p := range known {
			if slices.Contains(s.Ports, int(*p)) { // the others are not scanned
				first = append(first, int(*p))
			}
		}
	}
	slices.Sort(first)
	return joinPorts(slices.Compact(first)), nil
}

func joinPorts(ports []int) string {
	out := make([]string, len(ports))
	for i, p := range ports {
		out[i] = strconv.Itoa(p)
	}
	return strings.Join(out, ",")
}

// exclusions are the program's exclude rules that name hosts, in FastRecon's
// syntax. url_prefix and cidr exclusions cannot be pushed down: they are
// applied at ingestion.
func exclusions(rules []sqlcgen.ScopeRule) []string {
	var out []string
	for _, r := range rules {
		if r.Kind != scope.Exclude {
			continue
		}
		switch r.Matcher {
		case scope.FQDN:
			out = append(out, r.Pattern)
		case scope.Apex:
			out = append(out, r.Pattern, "*."+r.Pattern)
		}
	}
	// Sorted, so the same rules always send the same request.
	slices.Sort(out)
	return out
}
