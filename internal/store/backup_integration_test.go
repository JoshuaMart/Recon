//go:build integration

package store_test

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/exec"

	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

// backupHost is a container with the backup script the compose stacks run, on
// the image they run it on.
type backupHost struct {
	c   testcontainers.Container
	url string
}

// database creates a migrated database on the host, and returns it with the
// environment that points the script at it.
func (h backupHost) database(t *testing.T, name string) (*store.Store, []string) {
	t.Helper()
	ctx := context.Background()
	env := []string{"PGHOST=localhost", "PGUSER=recon", "PGPASSWORD=" + storetest.Password, "PGDATABASE=" + name, "BACKUP_DIR=/backups/" + name}
	h.run(t, env, "createdb", name)
	u, err := url.Parse(h.url)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	st, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if _, err := st.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	return st, env
}

func (h backupHost) write(t *testing.T, path, body string) {
	t.Helper()
	if err := h.c.CopyToContainer(context.Background(), []byte(body), path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func (h backupHost) run(t *testing.T, env []string, cmd ...string) string {
	t.Helper()
	code, out := h.exitCode(t, env, cmd...)
	if code != 0 {
		t.Fatalf("%v exited %d: %s", cmd, code, out)
	}
	return out
}

func (h backupHost) exitCode(t *testing.T, env []string, cmd ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	code, r, err := h.c.Exec(ctx, cmd, exec.Multiplexed(), exec.WithEnv(env))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return code, buf.String()
}

// TestBackup shares one container between its cases, each with a database and a
// backup directory of its own.
func TestBackup(t *testing.T) {
	script, err := os.ReadFile("../../deploy/compose/backup.sh")
	if err != nil {
		t.Fatal(err)
	}
	c, u := storetest.Start(t)
	h := backupHost{c, u}
	h.write(t, "/backup.sh", string(script))
	t.Run("a dump restores", h.dumpRestores)
	t.Run("a truncated dump is refused and changes nothing", h.truncatedDump)
	t.Run("a failed nightly dump keeps the good ones", h.failedNightlyDump)
	t.Run("an hour with a leading zero", h.hourWithALeadingZero)
}

func (h backupHost) dumpRestores(t *testing.T) {
	ctx := context.Background()
	st, env := h.database(t, "restores")
	want, err := st.Q.InstanceCreatedAt(ctx)
	if err != nil {
		t.Fatal(err)
	}
	file := strings.TrimSpace(h.run(t, env, "/backup.sh", "once"))
	if !strings.HasPrefix(file, "/backups/restores/recon-") || !strings.HasSuffix(file, ".dump") {
		t.Fatalf("unexpected dump path %q", file)
	}
	if out := h.run(t, env, "/backup.sh", "verify", file); !strings.Contains(out, "restore ok") {
		t.Fatalf("verify output: %s", out)
	}
	// Over the live database, after its data was damaged.
	if _, err := st.Pool.Exec(ctx, "UPDATE instance SET created_at = now() + interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	h.run(t, env, "/backup.sh", "restore", file)
	got, err := st.Q.InstanceCreatedAt(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(want) {
		t.Errorf("created_at after restore = %v, want %v", got, want)
	}
}

// A dump cut short must fail loudly and leave the database as it was: a pipeline
// without pipefail would report its restore as done.
func (h backupHost) truncatedDump(t *testing.T) {
	ctx := context.Background()
	st, env := h.database(t, "truncated")
	file := strings.TrimSpace(h.run(t, env, "/backup.sh", "once"))
	const cut = "/backups/truncated/cut.dump"
	// Its table of contents is whole and its last table is not: the fault shows
	// halfway through the restore, not before it.
	h.run(t, env, "sh", "-c", `head -c -20 `+file+` > `+cut+` && pg_restore --list `+cut)
	if _, err := st.Pool.Exec(ctx, "CREATE TABLE marker AS SELECT 'after the dump' AS v"); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"verify", "restore"} {
		if code, out := h.exitCode(t, env, "/backup.sh", command, cut); code == 0 {
			t.Errorf("%s of a truncated dump exited 0: %s", command, out)
		}
	}
	var got string
	if err := st.Pool.QueryRow(ctx, "SELECT v FROM marker").Scan(&got); err != nil || got != "after the dump" {
		t.Errorf("a failed restore changed the database: %q, %v", got, err)
	}
}

// night runs the loop until its first pause, as if the hour were now, with a pg_dump that writes a part and fails. It returns what the loop said.
func (h backupHost) night(t *testing.T, dir, now, backupHour string) string {
	t.Helper()
	h.write(t, "/fake/pg_dump", "#!/bin/sh\necho partial > \"${2#--file=}\"\nexit 1\n")
	h.write(t, "/fake/sleep", "#!/bin/sh\nkill $PPID\n")
	h.write(t, "/fake/date", "#!/bin/sh\n[ \"$2\" = +%H ] && echo "+now+" || exec /bin/date \"$@\"\n")
	return h.run(t, []string{"BACKUP_DIR=" + dir, "PGDATABASE=recon", "BACKUP_HOUR=" + backupHour},
		"sh", "-c", `PATH=/fake:$PATH sh /backup.sh loop 2>&1; [ $? -ge 128 ]`)
}

const dumpFailed = "backup failed, the previous dumps are kept"

// A nightly dump that fails must neither pass for a good one nor prune the
// others: loop calls once as a condition, where the shell ignores set -e.
func (h backupHost) failedNightlyDump(t *testing.T) {
	h.run(t, nil, "sh", "-c", `mkdir -p /b && touch -d '2020-01-01' /b/recon-20200101T030000Z.dump`)
	if out := h.night(t, "/b", "03", "3"); !strings.Contains(out, dumpFailed) {
		t.Fatalf("the dump was not tried: %s", out)
	}
	if got := strings.Fields(h.run(t, nil, "ls", "/b")); !slices.Equal(got, []string{"recon-20200101T030000Z.dump"}) {
		t.Errorf("after a failed dump /b holds %v, want the good one alone", got)
	}
}

// 08 and 09 are not octal numbers: read as such, the loop stops before its first
// pause, or never finds its hour, and no backup is ever made.
func (h backupHost) hourWithALeadingZero(t *testing.T) {
	for _, hour := range []string{"08", "8"} {
		if out := h.night(t, "/zero", "08", hour); !strings.Contains(out, dumpFailed) {
			t.Errorf("BACKUP_HOUR=%s, at 08: no dump was tried: %s", hour, out)
		}
	}
	if out := h.night(t, "/zero", "07", "08"); strings.Contains(out, dumpFailed) {
		t.Error("BACKUP_HOUR=08: a dump was tried at 07")
	}
}
