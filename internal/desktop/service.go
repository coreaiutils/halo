// Package desktop provides a UI-agnostic backend service for halo desktop
// frontends. It wraps halo's registry, store, agents, and skills
// packages without depending on any UI framework.
package desktop

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/native"
	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
	"github.com/alexrios/halo/internal/store"
)

// Service exposes halo repository, guidance, doctor, and skill
// operations for desktop UI frontends. The zero value is ready to use.
type Service struct {
	// UserHome optionally overrides os.UserHomeDir when locating global agent
	// skill directories (e.g. ~/.agents/skills). Leave empty in production.
	UserHome string
}

// RepoSummary describes a managed repository and its context stores.
type RepoSummary struct {
	Stores       []string
	Policy       string
	ID           string
	RealPath     string
	Name         string
	Store        string
	Agents       []string
	HasCanonical bool
	StoreExists  bool
}

// GuidanceDoc holds the canonical AGENTS.md content and metadata for a repo.
type GuidanceDoc struct {
	RepoID  string
	Path    string
	Content string
	Exists  bool
}

// StoreEntry describes a file or directory inside a repo's AI-context store.
type StoreEntry struct {
	Source      string
	StoreNumber int
	RelPath     string
	Name        string
	IsDir       bool
	Size        int64
	ModTime     time.Time
}

// AgentCheck reports whether a supported agent executable is available in PATH.
type AgentCheck struct {
	Kind       string
	Executable string
	Available  bool
	Path       string
}

// RepoHealth reports the health of one registered repository.
type RepoHealth struct {
	ID          string
	RealPath    string
	Name        string
	Agents      []string
	AgentsError string
	NativeError string
	StoreExists bool
	Healthy     bool
}

// DoctorReport summarizes agent, repository and skill health.
type DoctorReport struct {
	Agents      []AgentCheck
	Repos       []RepoHealth
	SkillIssues []string
	Healthy     bool
}

// SkillItem describes one discovered or referenced skill for an agent.
type SkillItem struct {
	Name      string
	Path      string
	Installed bool
	Global    bool
	MatchedBy string
	Visible   bool
}

// AgentSkillsReport summarizes an agent's discovered skills, global set, and
// optional per-repo selection.
type AgentSkillsReport struct {
	Agent         string
	SkillDirs     []string
	RulesFile     string
	HasRules      bool
	HideMode      string
	GlobalSkills  []string
	SelectedNames []string
	HiddenCount   int
	Skills        []SkillItem
	RepoEvaluated bool
}

// ListRepos returns all managed repositories sorted by real path.
func (s *Service) ListRepos() ([]RepoSummary, error) {
	reg, err := registry.Load()
	if err != nil {
		return nil, err
	}
	entries := reg.List()
	out := make([]RepoSummary, 0, len(entries))
	for _, e := range entries {
		summary, err := summarizeEntry(e)
		if err != nil {
			return nil, err
		}
		out = append(out, summary)
	}
	return out, nil
}

// InitRepo moves canonical files into the store and registers the repository.
func (s *Service) InitRepo(repoPath string, agentSelection string) (RepoSummary, error) {
	if strings.TrimSpace(repoPath) == "" {
		return RepoSummary{}, errors.New("repository path is required")
	}
	home, err := registry.Home()
	if err != nil {
		return RepoSummary{}, err
	}
	repo, err := resolveRepoPath(repoPath)
	if err != nil {
		return RepoSummary{}, err
	}

	selection := strings.TrimSpace(agentSelection)
	if selection == "" {
		selection = "all"
	}
	selected, err := agents.Selection(selection)
	if err != nil {
		return RepoSummary{}, err
	}

	reg, err := registry.Load()
	if err != nil {
		return RepoSummary{}, err
	}

	id := registry.ID(repo)
	storeDir := registry.StorePath(home, id)

	var enabled []agents.Kind
	if existing, ok := reg.ByRealPath(repo); ok {
		enabled, err = agents.Enabled(existing.Agents)
		if err != nil {
			return RepoSummary{}, fmt.Errorf("registry entry for %s: %w", repo, err)
		}
		id = existing.ID
		storeDir = existing.Store
	}

	merged := agents.Merge(enabled, selected)
	selectedManaged, err := agents.Managed(selected)
	if err != nil {
		return RepoSummary{}, err
	}
	_, err = store.MoveIn(repo, storeDir, selectedManaged)
	if err != nil {
		return RepoSummary{}, err
	}

	if _, err := store.Scaffold(
		storeDir,
		[]string{agents.CanonicalGuidance},
		agents.CanonicalGuidance,
		agents.CanonicalScaffold,
	); err != nil {
		return RepoSummary{}, err
	}

	var saved registry.Entry
	if err := registry.Update(func(reg *registry.Registry) error {
		if current, ok := reg.ByRealPath(repo); ok {
			currentAgents, err := agents.Enabled(current.Agents)
			if err != nil {
				return err
			}
			merged = agents.Merge(currentAgents, selected)
			id = current.ID
			storeDir = current.Store
		}
		saved = registry.Entry{
			ID:             id,
			RealPath:       repo,
			Store:          storeDir,
			Stores:         reg.Entries[id].Stores,
			ConflictPolicy: reg.Entries[id].ConflictPolicy,
			Agents:         agents.Strings(merged),
		}
		reg.Put(saved)
		return nil
	}); err != nil {
		return RepoSummary{}, err
	}

	return summarizeEntry(saved)
}

// ReadGuidance reads canonical AGENTS.md from the repository store.
func (s *Service) ReadGuidance(repoID string) (GuidanceDoc, error) {
	entry, err := lookupEntry(repoID)
	if err != nil {
		return GuidanceDoc{}, err
	}
	canonicalPath := filepath.Join(entry.Store, agents.CanonicalGuidance)
	doc := GuidanceDoc{RepoID: entry.ID, Path: canonicalPath}
	data, err := os.ReadFile(canonicalPath)
	if errors.Is(err, fs.ErrNotExist) {
		return doc, nil
	}
	if err != nil {
		return GuidanceDoc{}, err
	}
	doc.Content = string(data)
	doc.Exists = true
	return doc, nil
}

// SaveGuidance atomically writes canonical AGENTS.md in the repo's store.
func (s *Service) SaveGuidance(repoID, content string) error {
	entry, err := lookupEntry(repoID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(entry.Store, 0o755); err != nil {
		return err
	}
	target := filepath.Join(entry.Store, agents.CanonicalGuidance)
	return writeFileAtomic(target, []byte(content), 0o644)
}

// ListStoreFiles returns all files and directories inside the repo's store in
// lexical relative-path order. Returns an empty slice if the store directory
// does not exist yet.
func (s *Service) ListStoreFiles(repoID string) ([]StoreEntry, error) {
	entry, err := lookupEntry(repoID)
	if err != nil {
		return nil, err
	}
	out := []StoreEntry{}
	for i, root := range entry.StorePaths() {
		if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}

		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if path == root {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			out = append(out, StoreEntry{
				Source: root, StoreNumber: i + 1,
				RelPath: filepath.ToSlash(rel),
				Name:    d.Name(),
				IsDir:   d.IsDir(),
				Size:    info.Size(),
				ModTime: info.ModTime(),
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Doctor checks the local Codex binary, repositories and configured skills.
func (s *Service) Doctor() (DoctorReport, error) {
	report := DoctorReport{Healthy: true}

	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		p, err := exec.LookPath(spec.Executable)
		if err != nil {
			report.Healthy = false
		}
		report.Agents = append(report.Agents, AgentCheck{
			Kind:       string(kind),
			Executable: spec.Executable,
			Available:  err == nil,
			Path:       p,
		})
	}

	reg, err := registry.Load()
	if err != nil {
		return DoctorReport{}, err
	}
	for _, e := range reg.List() {
		rh := RepoHealth{
			ID:          e.ID,
			RealPath:    e.RealPath,
			Name:        filepath.Base(e.RealPath),
			StoreExists: dirExists(e.Store),
		}
		enabled, err := agents.Enabled(e.Agents)
		if err != nil {
			rh.AgentsError = err.Error()
		} else {
			rh.Agents = agents.Strings(enabled)
		}
		if err := native.CheckRoot(e.RealPath); err != nil {
			rh.NativeError = err.Error()
		} else if rh.StoreExists {
			if _, err := overlay.Build(e); err != nil {
				rh.NativeError = err.Error()
			}
		}
		rh.Healthy = rh.AgentsError == "" && rh.NativeError == "" && rh.StoreExists
		if !rh.Healthy {
			report.Healthy = false
		}
		report.Repos = append(report.Repos, rh)
	}

	home, err := registry.Home()
	if err != nil {
		return DoctorReport{}, err
	}
	issues, err := s.checkSkills(home)
	if err != nil {
		return DoctorReport{}, err
	}
	report.SkillIssues = issues
	if len(issues) > 0 {
		report.Healthy = false
	}
	return report, nil
}

// ListSkills discovers installed skills, loads global sets, and—when repoPath
// is non-empty—evaluates per-repo selection rules for Codex.
func (s *Service) ListSkills(repoPath string) ([]AgentSkillsReport, error) {
	home, err := registry.Home()
	if err != nil {
		return nil, err
	}

	var resolvedRepo string
	var repoRegistered bool
	var repoEnabled []agents.Kind
	if strings.TrimSpace(repoPath) != "" {
		resolvedRepo, err = canonical(repoPath)
		if err != nil {
			return nil, err
		}
		reg, err := registry.Load()
		if err != nil {
			return nil, err
		}
		if entry, ok := reg.ByRealPath(resolvedRepo); ok {
			repoRegistered = true
			repoEnabled, err = agents.Enabled(entry.Agents)
			if err != nil {
				return nil, fmt.Errorf("registry entry for %s: %w", entry.RealPath, err)
			}
		}
	}

	specs := skillAgents()
	reports := make([]AgentSkillsReport, 0, len(specs))

	for _, spec := range specs {
		dirs, err := s.globalSkillDirs(spec)
		if err != nil {
			return nil, err
		}
		all, err := skills.Discover(dirs...)
		if err != nil {
			return nil, err
		}
		global, err := skills.LoadGlobal(filepath.Join(home, spec.GlobalFile))
		if err != nil {
			return nil, err
		}
		rulesPath := filepath.Join(home, spec.RulesFile)
		cfg, err := skills.LoadRules(rulesPath)
		if err != nil {
			return nil, err
		}

		rep := AgentSkillsReport{
			Agent:        string(spec.Kind),
			SkillDirs:    dirs,
			RulesFile:    rulesPath,
			HasRules:     cfg != nil,
			GlobalSkills: slices.Clone(global),
		}

		matchedBy := map[string]string{}
		var selected []string

		if cfg != nil {
			rep.HideMode = cfg.HideMode()
			shouldEval := resolvedRepo != "" && (!repoRegistered || agents.Contains(repoEnabled, spec.Kind))
			if shouldEval {
				fired, err := skills.Explain(resolvedRepo, cfg.Rules)
				if err != nil {
					return nil, err
				}
				rep.RepoEvaluated = true
				for _, r := range fired {
					for _, name := range r.Skills {
						if slices.Contains(selected, name) {
							continue
						}
						selected = append(selected, name)
						matchedBy[name] = r.Match
					}
				}
				rep.SelectedNames = selected
				visibleSet := append(slices.Clone(global), selected...)
				_, hidden := skills.Partition(all, visibleSet)
				rep.HiddenCount = len(hidden)
			}
		}

		seen := make(map[string]bool, len(all))
		for _, sk := range all {
			seen[sk.Name] = true
			isGlobal := slices.Contains(global, sk.Name)
			match := matchedBy[sk.Name]
			visible := !rep.HasRules || !rep.RepoEvaluated || isGlobal || match != ""
			rep.Skills = append(rep.Skills, SkillItem{
				Name:      sk.Name,
				Path:      sk.Path,
				Installed: true,
				Global:    isGlobal,
				MatchedBy: match,
				Visible:   visible,
			})
		}

		// Surface configured but missing skills so the UI can warn the user.
		for _, name := range global {
			if seen[name] {
				continue
			}
			seen[name] = true
			rep.Skills = append(rep.Skills, SkillItem{
				Name:      name,
				Installed: false,
				Global:    true,
				MatchedBy: matchedBy[name],
				Visible:   false,
			})
		}
		for _, name := range selected {
			if seen[name] {
				continue
			}
			seen[name] = true
			rep.Skills = append(rep.Skills, SkillItem{
				Name:      name,
				Installed: false,
				Global:    false,
				MatchedBy: matchedBy[name],
				Visible:   false,
			})
		}

		reports = append(reports, rep)
	}

	return reports, nil
}

// SetGlobalSkill adds or removes skillName from agentKind's always-visible
// global skill set. When enabling a skill, it verifies the skill is installed.
func (s *Service) SetGlobalSkill(agentKind, skillName string, enabled bool) error {
	kind, err := agents.Parse(agentKind)
	if err != nil {
		return err
	}
	spec, err := agents.Get(kind)
	if err != nil {
		return err
	}
	if len(spec.GlobalSkills) == 0 {
		return fmt.Errorf("agent %q does not support managed skills", kind)
	}
	skillName = strings.TrimSpace(skillName)
	if skillName == "" {
		return errors.New("skill name is required")
	}

	if enabled {
		dirs, err := s.globalSkillDirs(spec)
		if err != nil {
			return err
		}
		all, err := skills.Discover(dirs...)
		if err != nil {
			return err
		}
		if !slices.Contains(skills.Names(all), skillName) {
			return fmt.Errorf("%s has no skill named %q", spec.Kind, skillName)
		}
	}

	home, err := registry.Home()
	if err != nil {
		return err
	}
	globalPath := filepath.Join(home, spec.GlobalFile)
	current, err := skills.LoadGlobal(globalPath)
	if err != nil {
		return err
	}

	var next []string
	if enabled {
		next = append([]string{}, current...)
		if !slices.Contains(next, skillName) {
			next = append(next, skillName)
		}
	} else {
		for _, n := range current {
			if n != skillName {
				next = append(next, n)
			}
		}
	}

	return skills.SaveGlobal(globalPath, next)
}

func (s *Service) checkSkills(home string) ([]string, error) {
	var issues []string
	for _, spec := range skillAgents() {
		dirs, err := s.globalSkillDirs(spec)
		if err != nil {
			return nil, err
		}
		all, err := skills.Discover(dirs...)
		if err != nil {
			return nil, err
		}
		names := skills.Names(all)

		global, err := skills.LoadGlobal(filepath.Join(home, spec.GlobalFile))
		if err != nil {
			issues = append(issues, err.Error())
		} else {
			for _, name := range global {
				if !slices.Contains(names, name) {
					issues = append(issues, fmt.Sprintf("%s global set references missing skill %q", spec.Kind, name))
				}
			}
		}

		cfg, err := skills.LoadRules(filepath.Join(home, spec.RulesFile))
		if err != nil {
			issues = append(issues, err.Error())
			continue
		}
		if cfg == nil {
			continue
		}
		for _, r := range cfg.Rules {
			for _, name := range r.Skills {
				if !slices.Contains(names, name) {
					issues = append(issues, fmt.Sprintf("%s rule %q references missing skill %q", spec.Kind, r.Match, name))
				}
			}
		}
	}
	return issues, nil
}

func (s *Service) globalSkillDirs(spec agents.Spec) ([]string, error) {
	home := s.UserHome
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}
	dirs := make([]string, len(spec.GlobalSkills))
	for i, rel := range spec.GlobalSkills {
		dirs[i] = filepath.Join(home, rel)
	}
	return dirs, nil
}

func skillAgents() []agents.Spec {
	var out []agents.Spec
	for _, kind := range agents.All() {
		if spec, _ := agents.Get(kind); len(spec.GlobalSkills) > 0 {
			out = append(out, spec)
		}
	}
	return out
}

func lookupEntry(repoID string) (registry.Entry, error) {
	if strings.TrimSpace(repoID) == "" {
		return registry.Entry{}, errors.New("repo id is required")
	}
	reg, err := registry.Load()
	if err != nil {
		return registry.Entry{}, err
	}
	entry, ok := reg.Entries[repoID]
	if !ok {
		return registry.Entry{}, fmt.Errorf("unknown repo id %q", repoID)
	}
	return entry, nil
}

func summarizeEntry(e registry.Entry) (RepoSummary, error) {
	enabled, err := agents.Enabled(e.Agents)
	if err != nil {
		return RepoSummary{}, fmt.Errorf("registry entry for %s: %w", e.RealPath, err)
	}
	return RepoSummary{
		ID:       e.ID,
		RealPath: e.RealPath,
		Name:     filepath.Base(e.RealPath),
		Store:    e.Store,
		Stores:   e.StorePaths(), Policy: e.Policy(),
		Agents:       agents.Strings(enabled),
		HasCanonical: fileExists(filepath.Join(e.Store, agents.CanonicalGuidance)),
		StoreExists:  dirExists(e.Store),
	}, nil
}

func resolveRepoPath(repoPath string) (string, error) {
	abs, err := filepath.Abs(repoPath)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("repository path %q: %w", repoPath, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("repository path %q is not a directory", repoPath)
	}
	if out, err := exec.Command("git", "-C", abs, "rev-parse", "--show-toplevel").Output(); err == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			return canonical(top)
		}
	}
	return canonical(abs)
}

func canonical(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	return abs, nil
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func dirExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".halo-write-*.tmp")
	if err != nil {
		return err
	}
	cleanup := func() { _ = os.Remove(tmp.Name()) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		cleanup()
		return err
	}
	return nil
}
