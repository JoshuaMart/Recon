-- The reports of remote jobs, between their arrival and their writing: a job
-- waits a few minutes for an answer, less than a large perimeter takes to write.

-- +goose Up
-- On the run and not only in the table below: what closes a run reads it under
-- the lock of the row.
ALTER TABLE run ADD COLUMN reported_at timestamptz;

CREATE TABLE run_report (
  run_id      uuid PRIMARY KEY REFERENCES run (id),
  body        bytea NOT NULL, -- as posted, compressed
  received_at timestamptz NOT NULL,
  attempts    int NOT NULL DEFAULT 0,
  due_at      timestamptz NOT NULL
);
-- Already compressed.
ALTER TABLE run_report ALTER COLUMN body SET STORAGE EXTERNAL;

-- +goose Down
DROP TABLE run_report;
ALTER TABLE run DROP COLUMN reported_at;
