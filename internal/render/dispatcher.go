package render

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/net/publicsuffix"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// Politeness bounds per target: a thousand vhosts on one origin are spread
// over time instead of hitting it together.
const (
	perHost   = 2
	perDomain = 4
	// raiseEvery successes add one slot back after a 429 halved them.
	raiseEvery = 20
	// faultPause is how long the dispatcher waits after the renderer failed
	// in a way that is not about the target.
	faultPause = 30 * time.Second
	// maxFaults such failures in a row on one asset make it the culprit: it is
	// put off, and the others go on.
	maxFaults = 3
	// pageSize and maxPages bound how far a pass looks down the queue.
	pageSize = 200
	maxPages = 10
	// healthEvery is how often a healthy renderer is asked for its version.
	healthEvery = time.Minute
	// gcEvery is how often unnamed screenshot files are collected.
	gcEvery = time.Hour
)

// Scanner is what the dispatcher needs from the Fingerprinter.
type Scanner interface {
	Scan(ctx context.Context, url string) (*fingerprint.Result, error)
	Health(ctx context.Context) (string, error)
}

// Dispatcher renders due assets at the pace the Fingerprinter sustains. The
// due date is the queue: nothing moves it but writing a result, so a refused,
// failed or interrupted render stays due and a restart loses nothing.
type Dispatcher struct {
	Writer  *Writer
	Scanner Scanner
	Log     *slog.Logger
	Max     int // the most renders in flight, below the Fingerprinter's own limit
	Tick    time.Duration
	// OnWritten is called after a render is written: technologies and
	// versions may have moved. Nil does nothing.
	OnWritten func()

	mu        sync.Mutex
	limit     int // current concurrency, halved on a 429
	successes int
	paused    time.Time
	inflight  map[uuid.UUID]bool
	// released holds the assets whose render ended since this pass read the
	// queue: the read is stale for them, it may still call them due.
	released map[uuid.UUID]bool
	// faults counts, per asset, the renders in a row the renderer failed on.
	faults     map[uuid.UUID]int
	hosts      map[string]int
	domains    map[string]int
	healthy    bool
	checked    bool // a first health check ran, so a down at start is logged once
	lastHealth time.Time
	wg         sync.WaitGroup
}

// Status is what the health route shows of the renderer.
type Status struct {
	Healthy  bool `json:"healthy"`
	InFlight int  `json:"in_flight"`
	Limit    int  `json:"limit"`
}

// Status reports the dispatcher's state.
func (d *Dispatcher) Status() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	return Status{Healthy: d.healthy, InFlight: len(d.inflight), Limit: d.limit}
}

func (d *Dispatcher) init() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.inflight == nil {
		d.inflight, d.hosts, d.domains = map[uuid.UUID]bool{}, map[string]int{}, map[string]int{}
		d.released, d.faults = map[uuid.UUID]bool{}, map[uuid.UUID]int{}
		d.limit = d.Max
	}
}

// Loop dispatches until ctx ends, then waits for the renders in flight.
func (d *Dispatcher) Loop(ctx context.Context) {
	d.init()
	t := time.NewTicker(d.Tick)
	defer t.Stop()
	var lastGC time.Time
	for {
		if err := d.Pass(ctx); err != nil && ctx.Err() == nil {
			d.Log.ErrorContext(ctx, "render dispatcher", "err", err)
		}
		if now := d.Writer.now(); now.Sub(lastGC) >= gcEvery {
			lastGC = now
			d.collectGarbage(ctx, now)
		}
		select {
		case <-ctx.Done():
			d.wg.Wait()
			return
		case <-t.C:
		}
	}
}

func (d *Dispatcher) collectGarbage(ctx context.Context, now time.Time) {
	n, err := CollectGarbage(ctx, d.Writer.Store.Q, d.Writer.Storage, now)
	if err != nil && ctx.Err() == nil {
		d.Log.ErrorContext(ctx, "screenshot garbage collection", "err", err)
	}
	if n > 0 {
		d.Log.InfoContext(ctx, "screenshot files collected", "deleted", n)
	}
}

// Pass checks the renderer, then starts as many due renders as the limits
// allow. Exported for tests, which drive passes themselves.
func (d *Dispatcher) Pass(ctx context.Context) error {
	d.init()
	now := d.Writer.now()
	d.mu.Lock()
	paused := now.Before(d.paused)
	d.mu.Unlock()
	if paused {
		return nil
	}
	if d.healthDue(now) {
		if up, err := d.checkHealth(ctx, now); err != nil || !up {
			return err
		}
	}

	d.mu.Lock()
	free := d.limit - len(d.inflight)
	// Ended before this read, a render's write is in it.
	clear(d.released)
	d.mu.Unlock()
	// Page through the queue until the free slots are filled: a head of the
	// queue held back by politeness (a thousand vhosts of one domain) must not
	// keep the slots idle while other targets wait behind it.
	for page := 0; free > 0 && page < maxPages; page++ {
		due, err := d.Writer.Store.Q.DueRenders(ctx, sqlcgen.DueRendersParams{
			Now: now, Lim: pageSize, Skip: int32(page) * pageSize, //nolint:gosec // bounded by maxPages
		})
		if err != nil {
			return err
		}
		for _, r := range due {
			if free == 0 {
				break
			}
			t := Target{
				AssetID: r.AssetID, ProgramID: r.ProgramID, Kind: r.Kind, Key: r.Key, Host: r.Host,
				Port: int(deref(r.Port)), Scheme: deref(r.Scheme),
			}
			if !d.claim(t) {
				continue
			}
			free--
			d.wg.Go(func() {
				defer d.release(t)
				d.render(ctx, t)
			})
		}
		if len(due) < pageSize {
			break
		}
	}
	return nil
}

func domainOf(host string) string {
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return d
	}
	return host
}

func (d *Dispatcher) claim(t Target) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	dom := domainOf(t.Host)
	if d.inflight[t.AssetID] || d.released[t.AssetID] || d.hosts[t.Host] >= perHost || d.domains[dom] >= perDomain {
		return false
	}
	d.inflight[t.AssetID] = true
	d.hosts[t.Host]++
	d.domains[dom]++
	return true
}

func (d *Dispatcher) release(t Target) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.inflight, t.AssetID)
	d.released[t.AssetID] = true
	less(d.hosts, t.Host)
	less(d.domains, domainOf(t.Host))
}

// less takes one off a count, and forgets a name that has none left.
func less(counts map[string]int, name string) {
	if counts[name]--; counts[name] <= 0 {
		delete(counts, name)
	}
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
