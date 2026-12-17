package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
)

// A snapshot outlives the child process so Codex can reopen skills
// on resume. Session IDs are client UUIDs, never paths or display names.
var validID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`).MatchString

type session struct{ Repo, Client, ID, Folder, Digest string }

func contains(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && filepath.IsLocal(rel)
}

func sessionBase(home string, e registry.Entry) (string, error) {
	root, err := overlay.Canonical(home)
	if err != nil {
		return "", err
	}
	base := filepath.Join(root, "native", registry.ID(e.RealPath), string(agents.Codex))
	if contains(e.RealPath, base) || contains(base, e.RealPath) {
		return "", errors.New("native session data must be outside the repository")
	}
	for _, dir := range []string{filepath.Join(root, "native"), filepath.Dir(base), base} {
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return "", fmt.Errorf("expected a private directory at %s", dir)
		}
	}
	return base, nil
}

func openSession(base string, e registry.Entry, id string, skillFlags []string) (string, string, error) {
	if id != "" {
		if !validID(id) {
			return "", "", errors.New("expected a native session UUID")
		}
		var s session
		b, err := os.ReadFile(filepath.Join(base, id+".json"))
		if err != nil {
			return "", "", fmt.Errorf("cannot resume native Codex session: %w", err)
		}
		if json.Unmarshal(b, &s) != nil || s.Repo != e.RealPath || s.Client != string(agents.Codex) || s.ID != id || !strings.HasPrefix(s.Folder, "snapshot-") || filepath.Base(s.Folder) != s.Folder {
			return "", "", errors.New("invalid native session binding")
		}
		dir := filepath.Join(base, s.Folder, "context")
		actual, err := filepath.EvalSymlinks(dir)
		if err != nil || actual != dir {
			return "", "", errors.New("missing or redirected native snapshot")
		}
		sum, err := Digest(dir)
		if err != nil {
			return "", "", err
		}
		if sum != s.Digest {
			return "", "", errors.New("native snapshot changed; start a new session")
		}
		return id, dir, nil
	}
	// A resumed conversation uses its snapshot even if a store is offline.
	for _, store := range e.StorePaths() {
		path, err := overlay.Canonical(store)
		if err != nil {
			return "", "", err
		}
		if contains(e.RealPath, path) || contains(path, e.RealPath) || contains(path, base) || contains(base, path) {
			return "", "", fmt.Errorf("overlapping native store %s", path)
		}
	}
	folder, err := os.MkdirTemp(base, "snapshot-")
	if err != nil {
		return "", "", err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(folder)
		}
	}()
	dir := filepath.Join(folder, "context")
	if err := Project(e, dir); err != nil {
		return "", "", err
	}
	sum, err := Digest(dir)
	if err != nil {
		return "", "", err
	}
	id, err = startCodex(e.RealPath, dir, skillFlags)
	if err != nil {
		return "", "", err
	}
	data, err := json.Marshal(session{e.RealPath, string(agents.Codex), id, filepath.Base(folder), sum})
	if err != nil {
		return "", "", err
	}
	binding := filepath.Join(folder, "session.json")
	if err := os.WriteFile(binding, data, 0600); err != nil {
		return "", "", err
	}
	// Publish only complete bindings, without replacing another session.
	if err := os.Link(binding, filepath.Join(base, id+".json")); err != nil {
		return "", "", err
	}
	keep = true
	return id, dir, nil
}
