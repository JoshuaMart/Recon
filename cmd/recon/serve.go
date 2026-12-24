package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/JoshuaMart/recon/internal/api"
	"github.com/JoshuaMart/recon/internal/config"
	"github.com/JoshuaMart/recon/internal/ct"
	"github.com/JoshuaMart/recon/internal/enrich"
	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/notify"
	"github.com/JoshuaMart/recon/internal/render"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/ui"
	"github.com/JoshuaMart/recon/internal/version"
)

// app is what the wiring steps share. Each step builds one component from the
// configuration, gives the API and the health watcher what they need of it,
// and adds its loop. Nothing runs before startLoops.
type app struct {
	cfg config.Config
	log *slog.Logger
	st  *store.Store

	evaluator *notify.Evaluator
	deps      api.Deps
	checks    []notify.Check
	loops     []func(context.Context)
}

// serve wires the components, starts the loops, and answers the API until ctx
// ends. The order of its steps is in docs/agents/architecture.md.
func serve(ctx context.Context, log *slog.Logger, cfg config.Loaded, st *store.Store) error {
	v, err := st.MigrateUp(ctx)
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "database ready", "schema_version", v)

	auth, err := api.NewAuth(cfg.APIKey, cfg.PublicURL)
	if err != nil {
		return err
	}
	geo, err := enrich.Open(cfg.GeoIPDir)
	if err != nil {
		return fmt.Errorf("geoip: %w", err)
	}
	if geo == nil {
		log.InfoContext(ctx, "no GeoLite2 files: ASN and country stay empty", "dir", cfg.GeoIPDir)
	}
	defer geo.Close()

	a := &app{
		cfg: cfg.Config, log: log, st: st,
		evaluator: &notify.Evaluator{
			Pool: st.Pool, Q: st.Q, Log: log, Now: time.Now, PublicURL: cfg.PublicURL,
			Every: 15 * time.Minute, Settle: 10 * time.Second,
		},
		deps: api.Deps{
			Log: log, DB: st, Store: st, Auth: auth, DefaultAutoScan: cfg.Discovery.AutoScan,
			Verification: cfg.Verification.Enabled, Settings: cfg.Page(), UI: ui.Embedded(),
		},
	}
	a.deps.Evaluate = a.evaluator.Kick

	sched := a.scheduler(ctx, geo)
	// Before any loop: it settles the runs the previous process left.
	if err := sched.Recover(ctx); err != nil {
		return err
	}
	a.loop(sched.Loop)
	a.renders(ctx)
	a.loop(a.maintain)
	a.loop(a.evaluator.Loop)
	a.notifications(ctx)
	a.scopeSync(ctx)
	a.certificates(ctx)
	a.loop((&notify.Watcher{
		Pool: st.Pool, Q: st.Q, Log: log, Now: time.Now, Checks: a.checks,
		BrokenAfter: cfg.Notify.BrokenAfter, Tick: time.Minute,
	}).Loop)
	// Off the startup path: the API answers while the inventory catches up.
	a.loop(a.refreshInventory)

	stop := a.startLoops(ctx)
	defer stop()
	return a.listen(ctx)
}

func (a *app) loop(f func(context.Context)) { a.loops = append(a.loops, f) }

// startLoops runs every loop on one context. stop ends them and waits: a loop
// still writing when the pool closes would lose what it was doing.
func (a *app) startLoops(ctx context.Context) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	for _, f := range a.loops {
		running.Go(func() { f(ctx) })
	}
	return func() {
		cancel()
		running.Wait()
	}
}

// scheduler builds the run queue with its runners.
func (a *app) scheduler(ctx context.Context, geo *enrich.GeoIP) *runs.Scheduler {
	vc := a.cfg.Verification
	if !vc.Enabled {
		a.log.InfoContext(ctx, "verification disabled: known hosts are not probed")
	}
	cad := lifecycle.DefaultCadences
	cad.Resolve, cad.Full, cad.Dormant = vc.Resolve, vc.Full, vc.Dormant
	sigs := make([]ingest.Signature, 0, len(vc.DeadOrigins))
	for _, d := range vc.DeadOrigins {
		sigs = append(sigs, ingest.Signature{Name: d.Name, Statuses: d.Statuses, Server: d.Server, Title: d.Title})
	}
	sched := &runs.Scheduler{
		GeoIP: geo, PublicURL: a.cfg.PublicURL, OnIngested: a.evaluator.Kick,
		Store: a.st, Log: a.log, Slots: a.cfg.FastRecon.Slots, Timeout: a.cfg.FastRecon.Timeout,
		Ports: a.cfg.Discovery.Ports, Tick: 5 * time.Second, Now: time.Now,
		Verification: vc.Enabled, Batch: vc.Batch, ArchiveAfter: vc.ArchiveAfter, Cadences: &cad, Signatures: sigs,
	}
	if f := a.cfg.FastRecon; f.URL != "" {
		sched.Runner = runs.NewServe(f.URL, f.APIToken, f.Timeout)
		a.checks = append(a.checks, notify.HTTPCheck("FastRecon", strings.TrimRight(f.URL, "/")+"/healthz"))
	} else {
		a.log.InfoContext(ctx, "no fastrecon.url: runs stay queued")
	}
	// The routes a job calls are always served: a job started before a
	// switch back to serve still delivers. Its tokens only need the API key.
	sched.Tokens = runs.NewTokens(a.cfg.APIKey)
	a.deps.RunJobs, a.deps.RunTokens = sched, sched.Tokens
	a.jobs(ctx, sched)
	return sched
}

// jobs sets the Scaleway runner, when it is configured.
func (a *app) jobs(ctx context.Context, sched *runs.Scheduler) {
	rc := a.cfg.Runner
	if rc.JobID == "" || rc.SecretKey == "" {
		return
	}
	jobs := &runs.Scaleway{Endpoint: rc.Endpoint, Region: rc.Region, JobID: rc.JobID, Secret: rc.SecretKey}
	// Followed whatever the provider, so a job is seen to its end.
	sched.Jobs, sched.JobSlots = jobs, rc.Slots
	sched.CallbackURL, sched.Grace, sched.ReportTimeout = a.cfg.CallbackBase(), rc.Grace, rc.ReportTimeout
	if rc.Provider != "scaleway" {
		return
	}
	sched.StartJobs = true
	// Read once: a misconfigured definition is said at boot, not by a first
	// run that dies.
	if err := jobs.Check(ctx, a.cfg.FastRecon.Timeout); err != nil {
		a.log.ErrorContext(ctx, "the Scaleway job definition is not usable as is", "err", err)
	}
	a.log.InfoContext(ctx, "recon and verification run as Scaleway jobs", "job", rc.JobID, "callback", a.cfg.CallbackBase())
}

// renders dispatches the services due to the browsers, when there are some.
func (a *app) renders(ctx context.Context) {
	rc, shots := a.cfg.Render, a.cfg.Screenshots
	if len(rc.Browsers) == 0 {
		a.log.InfoContext(ctx, "no render.browsers: renders stay due")
		return
	}
	storage := fingerprint.Dir{Root: shots.Dir}
	client := &fingerprint.Client{
		Browsers: rc.Browsers, Concurrency: rc.Concurrency, Timeout: rc.Timeout, PageTimeout: rc.PageTimeout,
		UserAgent: rc.UserAgent, Log: a.log.With("component", "fingerprinter"),
	}
	disp := &render.Dispatcher{
		Writer: &render.Writer{
			Store: a.st, Storage: storage, Now: time.Now,
			Settings: render.Settings{
				Periodic: rc.Periodic, Retry: rc.Retry, Quality: shots.Quality,
				Keep: shots.Keep, Jitter: render.DefaultSettings.Jitter,
			},
		},
		Scanner: client, Log: a.log, Max: rc.Concurrency, Tick: 2 * time.Second,
		OnWritten: a.evaluator.Kick,
	}
	a.deps.Storage, a.deps.Render = storage, disp.Status
	// Screenshots are only written with a renderer: without one their
	// directory may not even exist.
	a.checks = append(a.checks,
		notify.DiskCheck("screenshot disk", shots.Dir, shots.DiskThreshold),
		check("Chrome", "unreachable", func() bool { return disp.Status().Healthy }))
	a.loop(func(ctx context.Context) {
		defer client.Close() // once the renders in flight ended
		disp.Loop(ctx)
	})
}

// notifications sends what the outbox holds to the channels configured.
func (a *app) notifications(ctx context.Context) {
	n := a.cfg.Notify
	var channels []notify.Channel
	if n.DiscordURL != "" {
		channels = append(channels, notify.Discord{URL: n.DiscordURL})
	}
	if n.WebhookURL != "" {
		channels = append(channels, notify.Webhook{URL: n.WebhookURL, Header: n.WebhookHeader})
	}
	if len(channels) == 0 {
		a.log.InfoContext(ctx, "no notification channel: notifications are listed on the settings page only")
	}
	for _, c := range channels {
		a.deps.Channels = append(a.deps.Channels, c.Name())
	}
	a.loop((&notify.Sender{Q: a.st.Q, Channels: channels, Log: a.log, Now: time.Now, Tick: 15 * time.Second}).Loop)
}

// scopeSync follows the programs of a ScopesExtractor, when there is one.
func (a *app) scopeSync(ctx context.Context) {
	se := a.cfg.ScopesExtractor
	if se.URL == "" {
		a.log.InfoContext(ctx, "scope sync disabled: no scopes_extractor.url, manual programs only")
		return
	}
	syncer := &scope.Syncer{
		Store: a.st, Source: scope.NewClient(se.URL, se.APIKey, se.Timeout), Log: a.log,
		MaxRemovedRatio: se.MaxRemovedRatio, Now: time.Now,
		Refresh: func(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.Program, now time.Time) error {
			_, err := inventory.Refresh(ctx, q, p, a.cfg.Discovery.AutoScan, now)
			return err
		},
		Reschedule: inventory.SyncSchedule,
	}
	a.deps.Sync = syncer
	a.checks = append(a.checks, notify.SyncCheck(a.st.Q))
	a.loop(func(ctx context.Context) { syncer.Loop(ctx, se.Interval) })
}

// certificates reads the Certificate Transparency feed, when there is one.
func (a *app) certificates(ctx context.Context) {
	c := a.cfg.CT
	if c.URL == "" {
		a.log.InfoContext(ctx, "no ct.url: Certificate Transparency is off")
		return
	}
	stream := &ct.Stream{Store: a.st, URL: c.URL, Log: a.log, Now: time.Now, MaxPerHour: c.MaxPerHour, Reload: c.Reload}
	a.deps.CT = stream.Connected
	a.checks = append(a.checks, check("CT feed", "disconnected", stream.Connected))
	a.loop(stream.Loop)
}

// check watches a component that knows its own state.
func check(component, broken string, works func() bool) notify.Check {
	return notify.Check{Component: component, Probe: func(context.Context) (bool, string) {
		if works() {
			return true, ""
		}
		return false, broken
	}}
}

// maintain keeps the monthly partitions two months ahead, daily.
func (a *app) maintain(ctx context.Context) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := a.st.EnsurePartitions(ctx, time.Now()); err != nil {
				a.log.ErrorContext(ctx, "partition maintenance", "err", err)
			}
		}
	}
}

// refreshInventory catches the inventory up with the rules, once.
func (a *app) refreshInventory(ctx context.Context) {
	r, err := inventory.RefreshAll(ctx, a.st.Pool, a.st.Q, time.Now().UTC().Truncate(time.Microsecond))
	switch {
	case err != nil && ctx.Err() == nil:
		a.log.ErrorContext(ctx, "inventory refresh", "err", err)
	case r.Declared+r.Reclassified > 0:
		a.log.InfoContext(ctx, "inventory caught up with the rules", "declared", r.Declared, "reclassified", r.Reclassified)
	}
}

// listen answers the API until ctx ends, then gives the requests in flight 15
// seconds.
func (a *app) listen(ctx context.Context) error {
	srv := &http.Server{
		Addr:              a.cfg.HTTP.Addr,
		Handler:           api.Handler(a.deps),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		a.log.InfoContext(ctx, "listening", "addr", a.cfg.HTTP.Addr, "version", version.Version)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	a.log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
