package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Op identifies which mutating skills command produced a LastOp record, so
// each verb's scoped `undo` child (e.g. `halo skills migrate undo`) knows
// whether this record is actually its own to reverse.
type Op string

const (
	OpMigrate      Op = "migrate"
	OpGlobalAdd    Op = "global-add"
	OpGlobalRemove Op = "global-remove"
	OpRemove       Op = "remove"
)

// LastOp records the single most recent mutating skills operation, enough
// to reverse it. There is one shared record, not one per verb: each scoped
// `undo` command (`halo skills migrate undo`, `global add undo`, `global
// remove undo`, `remove undo`) only acts if this record's Op matches its
// own, and refuses otherwise. Undo supports only one step back: every
// mutating command overwrites this record on success, and undo deletes it
// after reversing, so a second undo has nothing left to do.
type LastOp struct {
	Op Op `json:"op"`
	// Names is the set actually affected by the operation (a diff against
	// prior state where relevant, not necessarily the raw command args).
	Names []string `json:"names"`
	// Agent identifies the global directory affected by migrate/global
	// operations. Empty records predate multi-agent support and mean Claude.
	Agent string `json:"agent,omitempty"`
	// WasGlobal is set only for OpRemove: the subset of Names that were
	// symlinked into Claude's global set before being trashed. It is retained
	// for decoding legacy undo records.
	WasGlobal []string `json:"wasGlobal,omitempty"`
	// WasGlobalByAgent records every global set a removed skill belonged to.
	WasGlobalByAgent map[string][]string `json:"wasGlobalByAgent,omitempty"`
}

// AgentOrClaude preserves the meaning of undo records written before
// multi-agent support.
func (op LastOp) AgentOrClaude() string {
	if op.Agent == "" {
		return "claude"
	}
	return op.Agent
}

// GlobalMemberships returns remove-time global membership in the current
// multi-agent form, folding legacy WasGlobal into Claude's membership.
func (op LastOp) GlobalMemberships() map[string][]string {
	out := make(map[string][]string, len(op.WasGlobalByAgent)+1)
	for agent, names := range op.WasGlobalByAgent {
		out[agent] = append([]string(nil), names...)
	}
	if len(op.WasGlobal) > 0 {
		out["claude"] = append(out["claude"], op.WasGlobal...)
	}
	return out
}

// LoadLastOp reads the last-operation record at path. A missing file means
// there is nothing to undo, not an error: it returns a nil record.
func LoadLastOp(path string) (*LastOp, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var op LastOp
	if err := json.Unmarshal(data, &op); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &op, nil
}

// SaveLastOp writes op to path atomically (temp file + rename), overwriting
// whatever was recorded before: only the single most recent operation is
// ever undoable.
func SaveLastOp(path string, op LastOp) error {
	data, err := json.MarshalIndent(op, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "skills-lastop-*.json.tmp")
	if err != nil {
		return err
	}
	cleanup := func() { _ = os.Remove(tmp.Name()) }
	if _, err := tmp.Write(data); err != nil {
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

// ClearLastOp deletes the last-operation record at path, so a subsequent
// undo reports nothing to do. A missing file is not an error.
func ClearLastOp(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Diff returns the elements of next not present in current, preserving
// next's order — used to record only the names an operation actually
// changed (e.g. `global add` on names already global adds nothing new).
func Diff(current, next []string) []string {
	seen := make(map[string]bool, len(current))
	for _, n := range current {
		seen[n] = true
	}
	var out []string
	for _, n := range next {
		if !seen[n] {
			out = append(out, n)
		}
	}
	return out
}
