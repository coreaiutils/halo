package skills

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscover(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(first, "plain", "SKILL.md"), "no frontmatter\n")
	writeFile(t, filepath.Join(first, "dir-name", "SKILL.md"), "---\ndescription: x\nname: \"real-name\"\n---\n")
	writeFile(t, filepath.Join(first, "no-skill-md", "README.md"), "")
	writeFile(t, filepath.Join(first, ".trash", "old", "SKILL.md"), "")
	writeFile(t, filepath.Join(second, "plain", "SKILL.md"), "")
	writeFile(t, filepath.Join(second, "target", "SKILL.md"), "")
	if err := os.Symlink(filepath.Join(second, "target"), filepath.Join(first, "linked")); err != nil {
		t.Fatal(err)
	}

	got, err := Discover(first, filepath.Join(t.TempDir(), "missing"), second)
	if err != nil {
		t.Fatal(err)
	}
	want := []Skill{
		{Name: "real-name", Path: filepath.Join(first, "dir-name", "SKILL.md")},
		{Name: "linked", Path: filepath.Join(first, "linked", "SKILL.md")},
		{Name: "plain", Path: filepath.Join(first, "plain", "SKILL.md"), Shadowed: []string{filepath.Join(second, "plain", "SKILL.md")}},
		{Name: "target", Path: filepath.Join(second, "target", "SKILL.md")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Discover =\n%+v\nwant\n%+v", got, want)
	}
}

func TestPartition(t *testing.T) {
	all := []Skill{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	shown, hidden := Partition(all, []string{"b", "missing"})
	if want := []Skill{{Name: "b"}}; !reflect.DeepEqual(shown, want) {
		t.Fatalf("shown = %v, want %v", shown, want)
	}
	if want := []Skill{{Name: "a"}, {Name: "c"}}; !reflect.DeepEqual(hidden, want) {
		t.Fatalf("hidden = %v, want %v", hidden, want)
	}
}

func TestCodexConfig(t *testing.T) {
	got := CodexConfig([]Skill{{Path: "/a/SKILL.md"}}, []Skill{{Path: `/b "q"/SKILL.md`}})
	want := `skills.config=[{path="/a/SKILL.md",enabled=true},{path="/b \"q\"/SKILL.md",enabled=false}]`
	if got != want {
		t.Fatalf("CodexConfig = %s, want %s", got, want)
	}
}
