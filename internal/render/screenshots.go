package render

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// screenshot keeps a render's screenshot unless it looks like the last one,
// and drops the rows beyond the cap. Files are never deleted here: keys are
// content-addressed and shared, so whether a file is still named is only safe
// to decide outside every render's transaction, by CollectGarbage.
func (w *Writer) screenshot(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, s fingerprint.Shot, now time.Time) error {
	last, err := q.LastScreenshot(ctx, id)
	switch {
	case err == nil && fingerprint.Distance(last.Phash, s.PHash) <= fingerprint.SameImage:
		return nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	if err := w.Storage.Put(ctx, s.Key, s.Image); err != nil {
		return err
	}
	if err := w.Storage.Put(ctx, s.ThumbKey, s.Thumb); err != nil {
		return err
	}
	if err := q.InsertScreenshot(ctx, sqlcgen.InsertScreenshotParams{
		AssetID: id, Key: s.Key, ThumbKey: s.ThumbKey, Phash: s.PHash,
		Bytes: int32(len(s.Image)), Width: int32(s.Width), Height: int32(s.Height), Now: now, //nolint:gosec // image sizes
	}); err != nil {
		return err
	}
	old, err := q.ScreenshotsBeyond(ctx, sqlcgen.ScreenshotsBeyondParams{AssetID: id, Keep: int32(w.Settings.Keep)}) //nolint:gosec // a small cap
	if err != nil {
		return err
	}
	for _, o := range old {
		if err := q.DeleteScreenshot(ctx, o.ID); err != nil {
			return err
		}
	}
	return nil
}

const (
	// gcGrace is how old a file must be before garbage collection may delete
	// it: a render writes its files before its transaction commits.
	gcGrace = time.Hour
	// gcBatch is how many files are looked up at once.
	gcBatch = 500
)

// CollectGarbage deletes the stored files no screenshot row names and older
// than the grace period: those of pruned rows and those of a render whose
// transaction rolled back. It returns how many it deleted.
func CollectGarbage(ctx context.Context, q *sqlcgen.Queries, storage fingerprint.Storage, now time.Time) (int, error) {
	var old []string
	if err := storage.List(ctx, func(key string, written time.Time) error {
		if now.Sub(written) >= gcGrace {
			old = append(old, key)
		}
		return nil
	}); err != nil {
		return 0, err
	}
	deleted := 0
	for batch := range slices.Chunk(old, gcBatch) {
		used, err := q.ScreenshotKeysInUse(ctx, batch)
		if err != nil {
			return deleted, err
		}
		for _, key := range batch {
			if slices.Contains(used, key) {
				continue
			}
			if err := storage.Delete(ctx, key); err != nil {
				return deleted, err
			}
			deleted++
		}
	}
	return deleted, nil
}
