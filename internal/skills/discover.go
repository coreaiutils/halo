package skills

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Skill is one skill an agent loads from a global skills directory.
type Skill struct {
	Name string // frontmatter name, or the directory name when absent
	Path string // the skill's SKILL.md

	// Shadowed lists same-named copies in later directories. Codex loads every
	// copy, so each one has to be disabled explicitly.
	Shadowed []string
}

// Discover lists the skills in dirs, in order. A skill is a directory (or a
// symlink to one) holding a SKILL.md. A missing dir is skipped; when a name
// appears in more than one dir, the first wins and records the others.
func Discover(dirs ...string) ([]Skill, error) {
	var out []Skill
	seen := map[string]int{} // name to index in out
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			path := filepath.Join(dir, e.Name(), "SKILL.md")
			if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
				continue
			}
			name := frontmatterName(path)
			if name == "" {
				name = e.Name()
			}
			if i, ok := seen[name]; ok {
				if !samePath(out[i].Path, path) {
					out[i].Shadowed = append(out[i].Shadowed, path)
				}
				continue
			}
			seen[name] = len(out)
			out = append(out, Skill{Name: name, Path: path})
		}
	}
	return out, nil
}

// samePath reports whether a and b resolve to one path. Codex resolves links
// before matching a path, so disabling an alias also disables its target.
func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// Names returns the names of skills, in order.
func Names(skills []Skill) []string {
	out := make([]string, len(skills))
	for i, s := range skills {
		out[i] = s.Name
	}
	return out
}

// Partition splits all into the skills named in visible and the rest.
func Partition(all []Skill, visible []string) (shown, hidden []Skill) {
	for _, s := range all {
		if slices.Contains(visible, s.Name) {
			shown = append(shown, s)
		} else {
			hidden = append(hidden, s)
		}
	}
	return shown, hidden
}

// frontmatterName returns the `name:` field from SKILL.md's YAML frontmatter,
// or "" if there is none. Agents key visibility settings by this name, which
// can differ from the directory name.
func frontmatterName(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return ""
	}
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "---" {
			return ""
		}
		if v, ok := strings.CutPrefix(line, "name:"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}
