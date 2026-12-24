//go:build integration

package search_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/search"
)

// change records one change on an asset, and returns its id.
func (w *world) change(t *testing.T, asset uuid.UUID, kind string, at time.Time, run *uuid.UUID) int64 {
	t.Helper()
	// The month of now may have begun after at.
	if err := w.st.EnsurePartitions(context.Background(), at); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := w.st.Pool.QueryRow(context.Background(), `INSERT INTO change (asset_id, program_id, kind, run_id, at)
		SELECT id, program_id, $2, $3, $4 FROM asset WHERE id = $1 RETURNING id`, asset, kind, run, at).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// feed reads the ids of a request's changes, page by page.
func (w *world) feed(t *testing.T, req search.FeedRequest) []int64 {
	t.Helper()
	req.Now = now
	if req.Limit == 0 {
		req.Limit = 100
	}
	ids := []int64{}
	for {
		page, err := search.Feed(context.Background(), w.st.Pool, req)
		if err != nil {
			t.Fatalf("%+v: %v", req, err)
		}
		if len(page.Changes) > req.Limit || len(ids) > 100 {
			t.Fatalf("a page of %d changes, %d read so far", len(page.Changes), len(ids))
		}
		for _, c := range page.Changes {
			ids = append(ids, c.ID)
		}
		if page.Next == "" {
			return ids
		}
		req.Cursor = page.Next
	}
}

// The changes of one report share its time: paging must not lose or repeat one.
func TestTheFeedWalksEveryChangeOnce(t *testing.T) {
	w := empty(t)
	a, b := w.host(t, "acme", "a", nil), w.host(t, "acme", "b", nil)
	var want []int64
	for _, at := range []time.Time{now.Add(-time.Minute), now} {
		for range 4 {
			want = append(want, w.change(t, a, "http_changed", at, nil), w.change(t, b, "http_changed", at, nil))
		}
	}
	slices.Reverse(want) // newest first
	for _, limit := range []int{1, 3, 16} {
		if got := w.feed(t, search.FeedRequest{Limit: limit}); !slices.Equal(got, want) {
			t.Errorf("by %d: %v, want %v", limit, got, want)
		}
	}
}

func TestTheFeedNarrowsToARunAndAQuery(t *testing.T) {
	w := empty(t)
	a, b := w.host(t, "acme", "a", nil), w.host(t, "acme", "b", nil)
	var runs [2]uuid.UUID
	for i := range runs {
		if err := w.st.Pool.QueryRow(context.Background(), `INSERT INTO run (program_id, kind, stage, trigger, state, queued_at)
			VALUES ($1, 'verification', 'full', 'schedule', 'succeeded', now()) RETURNING id`, w.programs["acme"]).Scan(&runs[i]); err != nil {
			t.Fatal(err)
		}
	}
	aOpened := w.change(t, a, "port_opened", now, &runs[0])
	bOpened := w.change(t, b, "port_opened", now, &runs[0])
	aClosed := w.change(t, a, "port_closed", now, &runs[1])
	byHand := w.change(t, a, "scope_changed", now, nil)
	for name, tc := range map[string]struct {
		req  search.FeedRequest
		want []int64
	}{
		"everything":              {search.FeedRequest{}, []int64{byHand, aClosed, bOpened, aOpened}},
		"a run":                   {search.FeedRequest{Run: &runs[0]}, []int64{bOpened, aOpened}},
		"a run, a query with OR":  {search.FeedRequest{Run: &runs[0], Query: "host:a OR host:c"}, []int64{aOpened}},
		"kinds of change":         {search.FeedRequest{Query: "change:port_closed,scope_changed"}, []int64{byHand, aClosed}},
		"not a kind, on an asset": {search.FeedRequest{Query: "host:a -change:scope_changed"}, []int64{aClosed, aOpened}},
	} {
		if got := w.feed(t, tc.req); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// Unseen is what happened to an asset since you looked at it. An ignored asset
// is not news, whenever it was looked at.
func TestUnseenLeavesOutWhatWasSeenOrIgnored(t *testing.T) {
	w := empty(t)
	looked := now.Add(-time.Hour)
	add := func(name, state string, seen *time.Time) (before, after int64) {
		id := w.host(t, "acme", name, nil)
		if state != "" {
			w.exec(t, `INSERT INTO triage (asset_id, state, seen_at) VALUES ($1, $2, $3)`, id, state, seen)
		}
		return w.change(t, id, "http_changed", looked.Add(-time.Minute), nil), w.change(t, id, "http_changed", looked.Add(time.Minute), nil)
	}
	newBefore, newAfter := add("new", "", nil)
	_, seenAfter := add("seen", "seen", &looked)
	notedBefore, notedAfter := add("noted", "interesting", nil) // triaged from a list, never opened
	add("ignored", "ignored", nil)

	want := []int64{notedAfter, seenAfter, newAfter, notedBefore, newBefore}
	if got := w.feed(t, search.FeedRequest{Unseen: true}); !slices.Equal(got, want) {
		t.Errorf("unseen = %v, want %v", got, want)
	}
	if n, err := search.UnseenCount(context.Background(), w.st.Pool); err != nil || n != len(want) {
		t.Errorf("count = %d, %v, want %d", n, err, len(want))
	}
	// Without the filter each row still says whether it is unseen.
	page, err := search.Feed(context.Background(), w.st.Pool, search.FeedRequest{Limit: 100, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	var marked []int64
	for _, c := range page.Changes {
		if c.Unseen {
			marked = append(marked, c.ID)
		}
	}
	if len(page.Changes) != 8 || !slices.Equal(marked, want) {
		t.Errorf("%d changes, marked unseen %v, want 8 and %v", len(page.Changes), marked, want)
	}
}

// Marking what a read shows is as opening each asset: what you said of it stays,
// and nothing else is touched.
func TestMarkSeenTouchesWhatTheReadShows(t *testing.T) {
	w := empty(t)
	for name, state := range map[string]string{"new": "", "known": "new", "noted": "interesting", "ignored": "ignored", "closed": ""} {
		id := w.host(t, "acme", name, nil)
		if state != "" {
			w.exec(t, `INSERT INTO triage (asset_id, state) VALUES ($1, $2)`, id, state)
		}
		kind := "port_opened"
		if name == "closed" {
			kind = "port_closed"
		}
		w.change(t, id, kind, now.Add(-time.Minute), nil)
		w.change(t, id, kind, now.Add(-time.Hour), nil)
	}
	req := search.FeedRequest{Query: "change:port_opened", Now: now}
	if n, err := search.MarkSeen(context.Background(), w.st.Pool, req); err != nil || n != 3 {
		t.Errorf("marked %d, %v, want the 3 assets of 6 changes", n, err)
	}
	for q, want := range map[string][]string{
		"triage:seen": {"known", "new"}, "triage:interesting": {"noted"}, "triage:ignored": {"ignored"}, "triage:new": {"closed"},
	} {
		if got := w.keys(t, q, search.ViewAssets); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", q, got, want)
		}
	}
	if got := w.feed(t, search.FeedRequest{Unseen: true}); len(got) != 2 {
		t.Errorf("%d changes left unseen, want the 2 of the port that closed", len(got))
	}
	var untouched int
	if err := w.st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM triage WHERE state = 'ignored' AND seen_at IS NULL`).Scan(&untouched); err != nil || untouched != 1 {
		t.Errorf("the ignored asset was marked: %d, %v", untouched, err)
	}
	if n, err := search.MarkSeen(context.Background(), w.st.Pool, req); err != nil || n != 0 {
		t.Errorf("a second time marked %d, %v", n, err)
	}
}
