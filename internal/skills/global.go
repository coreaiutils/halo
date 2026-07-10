package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// globalFile is the on-disk shape of the global skill set file.
type globalFile struct {
	Skills []string `json:"skills"`
}

// LoadGlobal reads the global skill set at path. A missing file means no
// global skills are configured yet, not an error: it returns a nil slice.
func LoadGlobal(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var gf globalFile
	if err := json.Unmarshal(data, &gf); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return gf.Skills, nil
}

// SaveGlobal writes the global skill set to path atomically (temp file +
// rename), mirroring internal/registry.Registry.Save's write discipline.
func SaveGlobal(path string, names []string) error {
	data, err := json.MarshalIndent(globalFile{Skills: names}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "skills-global-*.json.tmp")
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
