package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

// Snapshot makes a consistent copy of the store in a directory on the same disk. Blocks are links,
// the points in memory become one more block.
func (s *Store) Snapshot(ctx context.Context, dir string) error {
	// A snapshot does not have the late points that are still in memory.
	if err := s.db.CompactOOOHead(ctx); err != nil {
		return fmt.Errorf("snapshot metrics: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := s.db.Snapshot(dir, s.db.Head().MinTime() != math.MaxInt64); err != nil {
		return fmt.Errorf("snapshot metrics: %w", err)
	}
	// After the original points: those that are deleted in between are downsampled already.
	if err := s.thin.snapshot(filepath.Join(dir, ThinDir)); err != nil {
		return fmt.Errorf("snapshot downsampled metrics: %w", err)
	}
	return nil
}

func (t *thin) snapshot(dir string) error {
	t.mu.RLock() // blocks are not deleted meanwhile
	defer t.mu.RUnlock()
	if t.state.Until == 0 {
		return nil
	}
	for set, list := range t.blocks {
		for _, b := range list {
			if err := b.Snapshot(filepath.Join(dir, thinNames[set])); err != nil {
				return err
			}
		}
	}
	raw, err := json.Marshal(t.state)
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(dir, thinState), raw)
}
