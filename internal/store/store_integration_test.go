//go:build integration

package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

func migrator(t *testing.T, st *store.Store) *goose.Provider {
	t.Helper()
	p, sqlDB, err := st.Migrator()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return p
}

// A rollback leaves nothing behind, or the next upgrade fails on what is still
// there.
func TestMigrationsGoDownAndUpAgain(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t) // migrated up
	p := migrator(t, st)
	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("down to zero: %v", err)
	}
	var left []string
	if err := st.Pool.QueryRow(ctx, `SELECT COALESCE(array_agg(name ORDER BY name), '{}') FROM (
		SELECT relname::text AS name FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind IN ('r', 'p', 'v')
		UNION ALL
		SELECT proname::text FROM pg_proc WHERE pronamespace = 'public'::regnamespace) AS o`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(left, []string{"goose_db_version"}) {
		t.Errorf("migrating down left %v", left)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again after down: %v", err)
	}
	if _, err := st.Q.InstanceCreatedAt(ctx); err != nil {
		t.Errorf("baseline row missing after up: %v", err)
	}
}

// 00016 widens the AS number and repairs those an int had kept as negative. It
// runs once, on the inventory in service: on an empty table it shows nothing.
func TestTheASNMigrationRepairsExistingRows(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	p := migrator(t, st)
	if _, err := p.DownTo(ctx, 15); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `
		WITH p AS (INSERT INTO program (origin, name, created_at, updated_at) VALUES ('manual', 'Example', now(), now()) RETURNING id),
		a AS (INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		      SELECT id, 'fqdn', h, h, 'manual', 'in_scope', now(), now() FROM p, unnest(ARRAY['wide', 'narrow', 'none']) AS h
		      RETURNING id, program_id, key)
		INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, lifecycle_since, first_seen, last_seen, asn)
		SELECT id, program_id, 'fqdn', key, key, 'in_scope', 'active', now(), now(), now(),
		       CASE key WHEN 'wide' THEN -94967296 WHEN 'narrow' THEN 13335 END FROM a`); err != nil {
		t.Fatal(err)
	}
	check := func(step string, wide int64) {
		t.Helper()
		for key, want := range map[string]*int64{"wide": &wide, "narrow": new(int64(13335)), "none": nil} {
			var got *int64
			if err := st.Pool.QueryRow(ctx, `SELECT asn::bigint FROM asset_current WHERE key = $1`, key).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (want == nil) || (got != nil && *got != *want) {
				t.Errorf("%s: %s has the wrong AS number", step, key)
			}
		}
	}
	if _, err := p.UpTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	check("up", 4200000000)
	if _, err := p.DownTo(ctx, 15); err != nil {
		t.Fatal(err)
	}
	check("down", -94967296)
}

// 00018 reads the certificates already observed: without them, the names of the
// inventory in service would wait for the next answer of each service.
func TestTheMentionsMigrationReadsTheCertificatesKnown(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	p := migrator(t, st)
	if _, err := p.DownTo(ctx, 17); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsurePartitions(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `
		WITH p AS (INSERT INTO program (origin, name, created_at, updated_at) VALUES ('manual', 'Example', now(), now()) RETURNING id),
		a AS (INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		      SELECT id, 'service', h, h, 'fastrecon', 'in_scope', now(), now() FROM p, unnest(ARRAY['tls', 'plain']) AS h
		      RETURNING id, program_id, key),
		c AS (INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, lifecycle_since, first_seen, last_seen)
		      SELECT id, program_id, 'service', key, key, 'in_scope', 'active', now(), now(), now() FROM a)
		INSERT INTO observation (asset_id, layer, outcome, data, observed_at, last_confirmed_at)
		SELECT a.id, 'http', 'ok', d.data::jsonb, d.at, d.at FROM a JOIN (VALUES
		  ('tls', '{"tls":{"sans":["old.example.com"]}}', now() - interval '1 second'),
		  ('tls', '{"tls":{"sans":["a.example.com","b.example.com"]}}', now()),
		  ('plain', '{"status_code":200}', now())) AS d(key, data, at) ON d.key = a.key`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string][]string{"tls": {"a.example.com", "b.example.com"}, "plain": nil} {
		var got []string
		if err := st.Pool.QueryRow(ctx, `SELECT cert_names FROM asset_current WHERE key = $1`, key).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: names = %q, want %q", key, got, want)
		}
	}
	// A rollback must not trip over the rows the new source wrote.
	if _, err := st.Pool.Exec(ctx, `UPDATE asset SET discovery_source = 'mentioned'`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 17); err != nil {
		t.Errorf("down with mentioned hosts: %v", err)
	}
}
