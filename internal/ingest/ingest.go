package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/JoshuaMart/recon/internal/canon"
	"github.com/JoshuaMart/recon/internal/enrich"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// Summary is what ingesting one report did, kept on the run row.
type Summary struct {
	Hosts            int `json:"hosts"`
	OutsidePerimeter int `json:"outside_perimeter"`
	Invalid          int `json:"invalid"`
	NotReached       int `json:"not_reached"`
	// Nonexistent counts the names a recon enumerated that do not exist and that
	// the inventory did not hold: they are not kept.
	Nonexistent     int `json:"nonexistent"`
	AssetsCreated   int `json:"assets_created"`
	ServicesCreated int `json:"services_created"`
	Promoted        int `json:"promoted"`
	Transitions     int `json:"transitions"`
	ObsSubmitted    int `json:"observations_submitted"`
	ObsWritten      int `json:"observations_written"`
	// DedupRate is the share of submitted observations that only confirmed the
	// previous one. Expected above 0.9 on a repeated run.
	DedupRate    float64 `json:"dedup_rate"`
	Changes      int     `json:"changes"`
	TooManyPorts int     `json:"too_many_ports"`
	// RendersTriggered counts the services and URLs made due for a render.
	RendersTriggered int  `json:"renders_triggered"`
	Degraded         bool `json:"degraded"`
	SourcesFailing   int  `json:"sources_failing"`
}

// Input is a report and the run it answers.
type Input struct {
	Run sqlcgen.Run
	// Apex is a recon's perimeter: its wildcard. Empty for a verification,
	// whose perimeter is its target list.
	Apex       string
	Report     *Report
	Now        time.Time
	Log        *slog.Logger
	Signatures []Signature
	Cadences   *lifecycle.Cadences
	Rand       func() float64
	// Ports is the port list the run swept: a known service on a port outside
	// it was not measured.
	Ports []int
	// GeoIP enriches addresses; nil leaves ASN and country empty.
	GeoIP *enrich.GeoIP
}

// verify is a run over known hosts, the verification schedule's or the CT
// lane's, rather than a recon of a wildcard.
func (in Input) verify() bool { return in.Run.Kind == "verification" || in.Run.Kind == "candidate" }

type ingester struct {
	in  Input
	w   *inventory.Writer
	sum Summary
	// targets are a verification's hosts, nil for a recon.
	targets map[string]bool
	seen    map[string]bool
	// held are the dead names of a recon the inventory already has.
	held map[string]bool
}

// Ingest writes a report into the inventory, inside q's transaction.
func Ingest(ctx context.Context, q *sqlcgen.Queries, in Input) (Summary, error) {
	c, rules, err := inventory.Rules(ctx, q, in.Run.ProgramID)
	if err != nil {
		return Summary{}, err
	}
	// Paused while the run was out: its hosts must not get dates back.
	p, err := q.GetProgram(ctx, in.Run.ProgramID)
	if err != nil {
		return Summary{}, err
	}
	g := &ingester{
		in: in,
		w: &inventory.Writer{
			Q: q, ProgramID: in.Run.ProgramID, Classifier: c, RunID: &in.Run.ID, Now: in.Now,
			ProgramActive: p.State == "active", Cadences: in.Cadences, Rand: in.Rand,
		},
		seen: map[string]bool{},
	}
	if in.verify() {
		g.targets = make(map[string]bool, len(in.Run.Targets))
		for _, t := range in.Run.Targets {
			g.targets[t] = true
		}
	}
	g.sum.Degraded = len(in.Report.Run.Degraded) > 0
	for _, s := range in.Report.Sources {
		if s.Status != "ok" && s.Status != "skipped_no_key" {
			g.sum.SourcesFailing++
		}
	}
	if err := g.holdDead(ctx); err != nil {
		return Summary{}, err
	}
	for _, h := range in.Report.Hosts {
		if err := g.host(ctx, h); err != nil {
			return Summary{}, fmt.Errorf("host %q: %w", h.Host, err)
		}
	}
	if in.verify() {
		if err := g.unlisted(ctx); err != nil {
			return Summary{}, err
		}
	}
	if err := g.reclassify(ctx, rules); err != nil {
		return Summary{}, err
	}
	if g.sum.ObsSubmitted > 0 {
		g.sum.DedupRate = float64(g.sum.ObsSubmitted-g.sum.ObsWritten) / float64(g.sum.ObsSubmitted)
	}
	return g.sum, nil
}

// holdDead reads which of the names a recon found dead are in the inventory, in
// one query: old certificates list them by the hundred thousand.
func (g *ingester) holdDead(ctx context.Context) error {
	if g.in.verify() {
		return nil
	}
	var names []string
	for _, h := range g.in.Report.Hosts {
		if h.Status != "dead" {
			continue
		}
		if name, err := canon.FQDN(h.Host); err == nil {
			names = append(names, name)
		}
	}
	known, err := g.w.Q.KnownHosts(ctx, sqlcgen.KnownHostsParams{ProgramID: g.in.Run.ProgramID, Names: names})
	if err != nil {
		return err
	}
	g.held = make(map[string]bool, len(known))
	for _, k := range known {
		g.held[k] = true
	}
	return nil
}

// unlisted settles the targets the report does not mention at all (a truncated
// run). They were not reached: their date moves, nothing is counted.
func (g *ingester) unlisted(ctx context.Context) error {
	for _, t := range g.in.Run.Targets {
		if g.seen[t] {
			continue
		}
		g.sum.NotReached++
		a, err := g.known(ctx, t)
		if err != nil {
			return fmt.Errorf("target %q: %w", t, err)
		}
		if _, err := g.settle(ctx, a.ID, inventory.KindFQDN, nil, false); err != nil {
			return fmt.Errorf("target %q: %w", t, err)
		}
	}
	return nil
}

// reclassify runs when the rules are no longer those the report was taken with:
// a rule written meanwhile could not see what this transaction writes.
func (g *ingester) reclassify(ctx context.Context, taken []scope.Rule) error {
	_, now, err := inventory.Rules(ctx, g.w.Q, g.in.Run.ProgramID)
	if err != nil || sameRules(taken, now) {
		return err
	}
	_, err = inventory.Reclassify(ctx, g.w.Q, g.in.Run.ProgramID, g.in.Now)
	return err
}

func sameRules(a, b []scope.Rule) bool {
	return len(a) == len(b) && maps.Equal(ruleSet(a), ruleSet(b))
}

func ruleSet(rules []scope.Rule) map[scope.Rule]bool {
	set := make(map[scope.Rule]bool, len(rules))
	for _, r := range rules {
		set[r] = true
	}
	return set
}

// inPerimeter is the scanner kept honest: a recon reports on its wildcard, a
// verification on its targets, and nothing else.
func (g *ingester) inPerimeter(name string) bool {
	if g.in.verify() {
		return g.targets[name]
	}
	return name == g.in.Apex || strings.HasSuffix(name, "."+g.in.Apex)
}
