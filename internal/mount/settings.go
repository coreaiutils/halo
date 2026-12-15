package mount

import (
	"errors"
	"fmt"
	"slices"

	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
)

// ConfigureStores compares the displayed order with the current registry under
// the lock, so a stale UI cannot silently discard a concurrent CLI change.
func ConfigureStores(id string, previous, paths []string, policy string) error {
	return registry.Update(func(reg *registry.Registry) error {
		e, ok := reg.Entries[id]
		if !ok {
			return fmt.Errorf("unknown repository %s", id)
		}
		if !slices.Equal(previous, e.StorePaths()) {
			return errors.New("store order changed; refresh and retry")
		}
		if Mounted(e.Mount) {
			return errors.New("unmount the repository before changing its stores")
		}
		if len(paths) == 0 || !slices.Contains(paths, e.Store) {
			return errors.New("cannot remove the repository store")
		}
		e.Stores = paths
		e.ConflictPolicy = policy
		if _, err := overlay.Build(e); err != nil {
			return err
		}
		reg.Put(e)
		return nil
	})
}
