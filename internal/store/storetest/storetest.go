//go:build integration

// Package storetest gives integration tests a migrated PostgreSQL.
package storetest

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/JoshuaMart/recon/internal/store"
)

// Image is the image the compose stack runs.
const Image = "postgres:18-alpine"

// Password is the throwaway container's password.
const Password = "recon-test-password"

func run(ctx context.Context) (*postgres.PostgresContainer, string, error) {
	c, err := postgres.Run(ctx, Image,
		postgres.WithDatabase("recon"),
		postgres.WithUsername("recon"),
		postgres.WithPassword(Password),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, "", err
	}
	u, err := c.ConnectionString(ctx, "sslmode=disable")
	return c, u, err
}

// Start runs a container of its own, for a test that damages its database or
// runs commands inside, and returns it with its connection string.
func Start(t *testing.T) (*postgres.PostgresContainer, string) {
	t.Helper()
	c, u, err := run(context.Background())
	if c != nil {
		t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	}
	if err != nil {
		t.Fatal(err)
	}
	return c, u
}

// shared is the container of a package's tests, started by the first one and
// removed by testcontainers when the process ends. Its recon database is
// migrated once, then copied for each test: a copy takes milliseconds, a
// container and its migrations seconds.
var shared = sync.OnceValues(func() (string, error) {
	ctx := context.Background()
	_, u, err := run(ctx)
	if err != nil {
		return "", err
	}
	st, err := store.Open(ctx, u)
	if err != nil {
		return "", err
	}
	// Closed before any copy: PostgreSQL copies no database in use.
	defer st.Close()
	_, err = st.MigrateUp(ctx)
	return u, err
})

var copies atomic.Int64

// New returns an open store on a migrated database that is the test's own.
func New(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	server, err := shared()
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("test_%d", copies.Add(1))
	admin(t, server, "CREATE DATABASE "+name+" TEMPLATE recon")
	u, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	st, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		st.Close()
		admin(t, server, "DROP DATABASE "+name+" WITH (FORCE)")
	})
	return st
}

// admin runs one statement from the postgres database, so that no session
// holds the one it copies.
func admin(t *testing.T, server, sql string) {
	t.Helper()
	ctx := context.Background()
	u, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/postgres"
	c, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(ctx) }()
	if _, err := c.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
