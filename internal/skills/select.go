package skills

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// skipDirs are pruned from the fallback repo walk: they're either huge, foreign, or
// (for .git) never relevant to stack detection.
var skipDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
}

// maxContainsRead caps how much of a matched file Select reads when
// evaluating a Contains check, so a huge or binary file can't stall
// selection.
const maxContainsRead = 1 << 20 // 1MB

// Select lists repoDir's files once (see listFiles) and evaluates every rule against it, returning
// the deduplicated union of all Skills from rules that fire, in first-seen
// order.
//
// A rule's Match containing no "/" is checked against the basename of every
// file in the tree, at any depth (e.g. "go.mod", "*.sql"). A Match
// containing "/" is matched segment by segment against the file's path
// relative to repoDir, with filepath.Match applied within each segment; a
// segment that is exactly "**" additionally matches zero or more whole path
// segments (e.g. "sub/**/*.sql" matches at any depth under sub/). If Contains
// is set, a match is only counted when the file's content (up to
// maxContainsRead bytes) holds that substring. A malformed Match pattern is
// an error, not a silent non-match.
func Select(repoDir string, rules []Rule) ([]string, error) {
	fired, err := evaluate(repoDir, rules)
	if err != nil {
		return nil, err
	}
	var selected []string
	seen := map[string]bool{}
	for i, r := range rules {
		if !fired[i] {
			continue
		}
		for _, name := range r.Skills {
			if seen[name] {
				continue
			}
			seen[name] = true
			selected = append(selected, name)
		}
	}
	return selected, nil
}

// Explain reports which rules fired against repoDir, in rule order — unlike
// Select, it doesn't collapse them into a flat skill list, so a caller (e.g.
// `halo skills list`) can show which pattern is responsible for each
// selected skill.
func Explain(repoDir string, rules []Rule) ([]Rule, error) {
	fired, err := evaluate(repoDir, rules)
	if err != nil {
		return nil, err
	}
	var out []Rule
	for i, r := range rules {
		if fired[i] {
			out = append(out, r)
		}
	}
	return out, nil
}

// evaluate lists repoDir's files once and reports, per rule (by index), whether it
// fired. Every Match pattern is validated before any file is listed, so a
// typoed glob surfaces as an error immediately rather than silently
// selecting nothing.
func evaluate(repoDir string, rules []Rule) ([]bool, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	for _, r := range rules {
		if _, err := filepath.Match(r.Match, ""); err != nil {
			return nil, fmt.Errorf("rule %q: invalid match pattern: %w", r.Match, err)
		}
	}

	files, err := listFiles(repoDir)
	if err != nil {
		return nil, err
	}
	fired := make([]bool, len(rules))
	for _, rel := range files {
		for i, r := range rules {
			if fired[i] || !matchesRule(r.Match, rel) {
				continue
			}
			if r.Contains != "" {
				ok, err := fileContains(filepath.Join(repoDir, filepath.FromSlash(rel)), r.Contains)
				if err != nil || !ok {
					continue
				}
			}
			fired[i] = true
		}
		if allFired(fired) {
			break
		}
	}
	return fired, nil
}

// listFiles returns every file under repoDir as a "/"-separated relative
// path. Inside a git work tree it asks git for tracked plus untracked,
// non-ignored files, so build output and dependency trees never get walked;
// anywhere else it falls back to a walk that prunes skipDirs.
func listFiles(repoDir string) ([]string, error) {
	out, err := exec.Command("git", "-C", repoDir, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err == nil {
		var files []string
		for f := range strings.SplitSeq(string(out), "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
		return files, nil
	}

	var files []string
	err = filepath.WalkDir(repoDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != repoDir && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(repoDir, path)
		if err != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}

func allFired(fired []bool) bool {
	for _, f := range fired {
		if !f {
			return false
		}
	}
	return true
}

// matchesRule reports whether rel (a repo-relative file path) matches
// pattern, per the rules documented on Select.
func matchesRule(pattern, rel string) bool {
	if !strings.Contains(pattern, "/") {
		ok, err := filepath.Match(pattern, filepath.Base(rel))
		return err == nil && ok
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(rel, "/"))
}

// matchSegments matches a "/"-split pattern against a "/"-split relative
// path, segment by segment, with filepath.Match applied within each segment
// (so "*" never crosses a "/", same as filepath.Match's own semantics when
// given the whole path in one call). A segment that is exactly "**"
// additionally matches zero or more whole path segments, giving rules a way
// to anchor a pattern at an arbitrary depth that filepath.Match alone can't
// express.
func matchSegments(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		if matchSegments(pattern[1:], path) {
			return true
		}
		return len(path) > 0 && matchSegments(pattern, path[1:])
	}
	if len(path) == 0 {
		return false
	}
	ok, err := filepath.Match(pattern[0], path[0])
	return err == nil && ok && matchSegments(pattern[1:], path[1:])
}

// fileContains reports whether the regular file at path holds substr within
// its first maxContainsRead bytes.
func fileContains(path, substr string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() {
		return false, nil
	}
	buf := make([]byte, min(fi.Size(), int64(maxContainsRead)))
	if _, err := io.ReadFull(f, buf); err != nil && err != io.ErrUnexpectedEOF {
		return false, err
	}
	return strings.Contains(string(buf), substr), nil
}
