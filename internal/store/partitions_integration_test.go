//go:build integration

package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/store/storetest"
)

// What is written carries UTC dates: a host ahead of UTC that enters a month
// first must still create the one that is ending.
func TestPartitionsFollowTheUTCMonth(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	now := time.Date(2040, 11, 1, 0, 30, 0, 0, time.FixedZone("ahead", 2*60*60))
	if err := st.EnsurePartitions(ctx, now); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"observation_y2040m10", "change_y2040m10"} {
		var exists bool
		if err := st.Pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", name).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Errorf("no partition %s for %s", name, now.UTC())
		}
	}
}
