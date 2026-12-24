//go:build integration

package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/store/storetest"
)

// There is no default partition: a month nobody created refuses every write,
// and ingestion stops.
func TestPartitionsExistAheadOfTheirMonth(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	for _, tc := range []struct {
		name   string
		now    time.Time
		months []string
	}{
		// Stored dates are UTC: a host ahead of it that enters a month first must
		// still create the one that is ending.
		{"a host ahead of UTC", time.Date(2040, 11, 1, 0, 30, 0, 0, time.FixedZone("ahead", 2*60*60)), []string{"2040m10", "2040m11", "2040m12"}},
		// A month added to the 31st lands in March, and February is skipped.
		{"the end of January", time.Date(2041, 1, 31, 23, 30, 0, 0, time.UTC), []string{"2041m01", "2041m02", "2041m03"}},
		{"the end of a year", time.Date(2042, 12, 5, 0, 0, 0, 0, time.UTC), []string{"2042m12", "2043m01", "2043m02"}},
	} {
		// Twice: the daily maintenance finds them already there.
		for range 2 {
			if err := st.EnsurePartitions(ctx, tc.now); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
		}
		for _, month := range tc.months {
			for _, table := range []string{"observation_y", "change_y"} {
				var exists bool
				if err := st.Pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table+month).Scan(&exists); err != nil {
					t.Fatal(err)
				}
				if !exists {
					t.Errorf("%s: no partition %s%s", tc.name, table, month)
				}
			}
		}
	}
}
