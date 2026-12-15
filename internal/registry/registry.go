// Package registry tracks the repos halo manages and where their AI-context
// stores and mountpoints live. State is a single JSON file under ~/.halo so the
// real repositories stay pristine.
package registry

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// Entry is one managed repository.
type Entry struct {
	Stores         []string `json:"stores,omitempty"` // ordered, including Store when configured
	ConflictPolicy string   `json:"conflict_policy,omitempty"`

	ID       string   `json:"id"`               // stable slug+hash derived from RealPath
	RealPath string   `json:"real_path"`        // canonical absolute path of the repo
	Store    string   `json:"store"`            // absolute path of the AI-context store
	Mount    string   `json:"mount"`            // absolute path of the union mountpoint
	Agents   []string `json:"agents,omitempty"` // enabled clients; missing means legacy Claude-only
}

func (e Entry) StorePaths() []string {
	if len(e.Stores) == 0 {
		return []string{e.Store}
	}
	return slices.Clone(e.Stores)
}

func (e Entry) Policy() string { return cmp.Or(e.ConflictPolicy, "block") }

// Registry is the on-disk index of managed repos.
type Registry struct {
	Entries map[string]Entry `json:"entries"` // keyed by Entry.ID
}

var slugRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// Home returns the halo home directory (~/.halo), honoring HALO_HOME for tests.
func Home() (string, error) {
	if h := os.Getenv("HALO_HOME"); h != "" {
		return h, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".halo"), nil
}

func path() (string, error) {
	h, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "registry.json"), nil
}

// ID derives a stable identifier for a repo from its canonical root path: a
// readable basename slug plus a short hash so distinct repos with the same
// basename never collide.
func ID(realPath string) string {
	base := slugRe.ReplaceAllString(filepath.Base(realPath), "-")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "repo"
	}
	sum := sha256.Sum256([]byte(realPath))
	return fmt.Sprintf("%s-%s", base, hex.EncodeToString(sum[:])[:8])
}

// StorePath returns the store directory for a repo id.
func StorePath(home, id string) string { return filepath.Join(home, "store", id) }

// MountPath returns the mountpoint for a repo id.
func MountPath(home, id string) string { return filepath.Join(home, "mnt", id) }

// Load reads the registry, returning an empty one if it does not exist yet.
func Load() (*Registry, error) {
	p, err := path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return &Registry{Entries: map[string]Entry{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var r Registry
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	if r.Entries == nil {
		r.Entries = map[string]Entry{}
	}
	return &r, nil
}

// Save writes the registry atomically (unique temp file + rename). A unique temp
// name (rather than a fixed registry.json.tmp) keeps concurrent halo processes
// from clobbering each other's in-flight write, and the rename keeps readers
// from ever seeing a partial file.
func (r *Registry) Save() error {
	p, err := path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "registry-*.json.tmp")
	if err != nil {
		return err
	}
	// On any failure before the rename, drop the orphaned temp file.
	cleanup := func() { _ = os.Remove(tmp.Name()) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	// fsync so the rename can't expose a metadata-only (zero-length) file after a crash.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		cleanup()
		return err
	}
	return nil
}

// Update runs a read-modify-write under an interprocess lock so concurrent halo
// processes can't lose each other's updates. The flock spans Load → mutate →
// Save; without it two processes could both Load the same registry and the
// second Save would silently drop the first's entry.
func Update(mutate func(*Registry) error) error {
	h, err := Home()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(h, 0o755); err != nil {
		return err
	}
	// The lock file persists; it carries no data and only serves as the flock target.
	lock, err := os.OpenFile(filepath.Join(h, "registry.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	r, err := Load()
	if err != nil {
		return err
	}
	if err := mutate(r); err != nil {
		return err
	}
	return r.Save()
}

// Put inserts or replaces an entry.
func (r *Registry) Put(e Entry) { r.Entries[e.ID] = e }

// ByRealPath returns the entry whose RealPath matches, if any.
func (r *Registry) ByRealPath(realPath string) (Entry, bool) {
	for _, e := range r.Entries {
		if e.RealPath == realPath {
			return e, true
		}
	}
	return Entry{}, false
}

// List returns entries sorted by real path for stable output.
func (r *Registry) List() []Entry {
	out := slices.Collect(maps.Values(r.Entries))
	slices.SortFunc(out, func(a, b Entry) int { return cmp.Compare(a.RealPath, b.RealPath) })
	return out
}
