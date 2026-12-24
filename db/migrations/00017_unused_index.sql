-- +goose Up
-- apex: compiles to a LIKE on host: nothing reads the reversed name, and every
-- write to asset_current paid for it.
DROP INDEX asset_current_suffix;

-- +goose Down
CREATE INDEX asset_current_suffix ON asset_current (reverse(host));
