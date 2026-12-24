package main

import (
	"context"
	"time"

	"github.com/JoshuaMart/recon/internal/inventory"
)

// mentionsEvery is how often the hosts named by certificates and pages are
// looked for. They are read from the database: a report or a render is never
// waited for.
const mentionsEvery = 15 * time.Minute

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

// followInventory catches the inventory up with the rules, once, then declares
// the hosts its certificates and pages name.
func (a *app) followInventory(ctx context.Context) {
	a.refreshInventory(ctx)
	t := time.NewTicker(mentionsEvery)
	defer t.Stop()
	for {
		n, err := inventory.DeclareMentions(ctx, a.st.Pool, a.st.Q, time.Now().UTC().Truncate(time.Microsecond))
		if err != nil && ctx.Err() == nil {
			a.log.ErrorContext(ctx, "declaring the hosts mentioned", "err", err)
		}
		if n > 0 {
			a.log.InfoContext(ctx, "hosts mentioned by certificates and pages declared", "hosts", n)
			a.evaluator.Kick()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
