-- name: EnqueueRun :one
INSERT INTO run (program_id, kind, stage, wildcard_id, trigger, queued_at)
VALUES ($1, $2, $3, sqlc.narg(wildcard_id), $4, sqlc.arg(now)::timestamptz)
ON CONFLICT (wildcard_id) WHERE state IN ('queued', 'running') DO NOTHING
RETURNING *;

-- A runner claims the next run of the kinds it takes.
-- name: ClaimQueuedRun :one
UPDATE run SET state = 'running', started_at = sqlc.arg(now)::timestamptz, deadline = sqlc.arg(deadline)::timestamptz,
  runner = sqlc.arg(runner)
WHERE id = (
  SELECT r.id FROM run r JOIN program p ON p.id = r.program_id
  WHERE r.state = 'queued' AND p.state = 'active' AND r.kind = ANY(sqlc.arg(kinds)::text[])
  -- A name from a certificate is worth minutes: it goes ahead of the queue.
  ORDER BY (r.kind = 'candidate') DESC, r.queued_at, r.id
  LIMIT 1 FOR UPDATE OF r SKIP LOCKED
)
RETURNING *;

-- A verification or candidate run queued for a program paused since is never
-- claimed, and one of each kind may wait over all programs: it would block the
-- others. Its hosts lost their dates, and get new ones with the program.
-- name: DropStrandedRuns :execrows
UPDATE run r SET state = 'failed', finished_at = sqlc.arg(now)::timestamptz, error = 'the program is ' || p.state
FROM program p
WHERE p.id = r.program_id AND p.state <> 'active' AND r.state = 'queued' AND r.kind IN ('verification', 'candidate');

-- The programs whose last runs of this kind failed, and that wait before the
-- next one: a minute, doubled at each failure in a row, half an hour at most.
-- Their hosts are still due, so without this the same run is queued at once.
-- name: WaitingPrograms :many
SELECT r.program_id FROM run r
WHERE r.kind = $1 AND r.state IN ('failed', 'timed_out') AND r.started_at IS NOT NULL
  AND r.queued_at > sqlc.arg(now)::timestamptz - interval '1 day'
  AND NOT EXISTS (SELECT 1 FROM run s WHERE s.program_id = r.program_id AND s.kind = r.kind
                  AND s.state = 'succeeded' AND s.queued_at > r.queued_at)
GROUP BY r.program_id
HAVING max(r.finished_at) + LEAST(interval '1 minute' * power(2, LEAST(count(*) - 1, 10)), interval '30 minutes') > sqlc.arg(now)::timestamptz;

-- name: CountRunning :one
SELECT count(*)::int FROM run WHERE state = 'running' AND runner = $1;

-- name: SetExternalID :exec
UPDATE run SET external_id = $2 WHERE id = $1;

-- The jobs a remote runner is waited for: their state is read every minute. Not
-- once the report is here: a job that ends with an error code after posting it is
-- called failed by the platform.
-- name: RunningJobs :many
SELECT id, kind, wildcard_id, external_id FROM run
WHERE state = 'running' AND runner = 'scaleway' AND external_id IS NOT NULL AND reported_at IS NULL;

-- name: RequeueRun :exec
UPDATE run SET state = 'queued', started_at = NULL, deadline = NULL WHERE id = $1 AND state = 'running';

-- name: FinishRun :execrows
UPDATE run
SET state = sqlc.arg(state), finished_at = sqlc.arg(now)::timestamptz, error = sqlc.narg(error),
    report_meta = sqlc.narg(report_meta)::jsonb, ingest = sqlc.narg(ingest)::jsonb
WHERE id = sqlc.arg(id) AND state = 'running';

-- A run whose report is here is only waiting to be written.
-- name: TimeOutRuns :many
UPDATE run SET state = 'timed_out', finished_at = sqlc.arg(now)::timestamptz, error = 'deadline passed'
WHERE state = 'running' AND deadline < sqlc.arg(now)::timestamptz AND reported_at IS NULL
RETURNING id, kind, wildcard_id, runner, external_id;

-- Only serve's: a synchronous call does not survive its caller, a job does
-- and is still waited for.
-- name: FailInterruptedRuns :many
UPDATE run SET state = 'failed', finished_at = sqlc.arg(now)::timestamptz, error = 'interrupted: the process stopped during the run'
WHERE state = 'running' AND runner = 'serve'
RETURNING id, kind, wildcard_id;

-- name: GetRun :one
SELECT * FROM run WHERE id = $1;

-- name: ListRuns :many
SELECT sqlc.embed(r), w.apex FROM run r LEFT JOIN wildcard w ON w.id = r.wildcard_id
WHERE (sqlc.narg(program_id)::uuid IS NULL OR r.program_id = sqlc.narg(program_id))
ORDER BY r.queued_at DESC, r.id DESC
LIMIT sqlc.arg(lim);

-- name: ListOpenRules :many
SELECT * FROM scope_rule WHERE program_id = $1 AND valid_to IS NULL;

-- name: GetWildcard :one
SELECT w.*, (r.valid_to IS NULL)::bool AS rule_in_force FROM wildcard w JOIN scope_rule r ON r.id = w.rule_id WHERE w.id = $1;

-- name: OldestWildcards :many
SELECT w.id, w.program_id FROM wildcard w
JOIN scope_rule r ON r.id = w.rule_id
JOIN program p ON p.id = w.program_id
WHERE r.valid_to IS NULL AND p.state = 'active'
  AND (sqlc.narg(program_id)::uuid IS NULL OR w.program_id = sqlc.narg(program_id))
  AND NOT EXISTS (SELECT 1 FROM run x WHERE x.wildcard_id = w.id AND x.state IN ('queued', 'running'))
ORDER BY w.last_recon_at NULLS FIRST, w.created_at, w.id
LIMIT sqlc.arg(lim);

-- name: NewWildcards :many
SELECT w.id FROM wildcard w WHERE w.program_id = $1 AND w.created_at = sqlc.arg(now)::timestamptz;

-- name: MarkWildcardRecon :exec
UPDATE wildcard SET last_recon_at = sqlc.arg(now)::timestamptz, last_recon_run = sqlc.arg(run_id),
  assets_found = (SELECT count(*) FROM asset WHERE asset.wildcard_id = wildcard.id)
WHERE wildcard.id = sqlc.arg(id);

-- The run a report is ingested for, locked for the transaction: a second copy
-- posted meanwhile finds it taken and is answered at once.
-- name: LockRunningRun :one
SELECT id FROM run WHERE id = $1 AND state = 'running' FOR UPDATE NOWAIT;

-- What the activity panel lists: every run in flight, and the next queued.
-- name: ActiveRuns :many
SELECT r.id, r.kind, r.stage, r.state, r.runner, r.trigger, r.queued_at, r.started_at, r.deadline,
  COALESCE(cardinality(r.targets), 0)::int AS targets, w.apex, p.name AS program
FROM run r JOIN program p ON p.id = r.program_id LEFT JOIN wildcard w ON w.id = r.wildcard_id
WHERE r.state IN ('running', 'queued')
ORDER BY r.state DESC, r.started_at, r.queued_at, r.id
LIMIT 50;

-- name: QueuedRunCount :one
SELECT count(*)::int FROM run WHERE state = 'queued';
