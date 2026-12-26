-- A job's report is here. No row when it already was, or when the run ended.
-- name: MarkReported :execrows
UPDATE run SET reported_at = sqlc.arg(now)::timestamptz WHERE id = $1 AND state = 'running' AND reported_at IS NULL;

-- name: StoreReport :exec
INSERT INTO run_report (run_id, body, received_at, due_at)
VALUES ($1, $2, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz);

-- The next report to write, its attempt counted before it is made: a report that
-- takes the process down with it is not tried forever.
-- name: ClaimReport :one
UPDATE run_report SET attempts = attempts + 1,
  due_at = sqlc.arg(now)::timestamptz + interval '1 minute' * power(2, attempts)
WHERE run_id = (
  SELECT run_id FROM run_report WHERE due_at <= sqlc.arg(now)::timestamptz ORDER BY due_at, run_id LIMIT 1
)
RETURNING run_id, body, attempts;

-- The attempt was cut short by a shutdown: it does not count.
-- name: ReleaseReport :exec
UPDATE run_report SET attempts = attempts - 1, due_at = received_at WHERE run_id = $1;

-- name: DropReport :exec
DELETE FROM run_report WHERE run_id = $1;
