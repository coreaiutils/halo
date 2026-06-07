package registry

import "testing"

// ID must be stable for a path and must not collide for distinct repos that
// happen to share a basename — otherwise two repos would share one store.
func TestID(t *testing.T) {
	const path = "/home/a/myrepo"
	first, second := ID(path), ID(path)
	if first != second {
		t.Fatal("ID must be stable for the same path")
	}
	if ID("/home/a/myrepo") == ID("/home/b/myrepo") {
		t.Fatal("distinct repos with the same basename must not collide")
	}
}

// List returns entries sorted by RealPath so command output is deterministic.
func TestListSorted(t *testing.T) {
	r := &Registry{Entries: map[string]Entry{}}
	for _, p := range []string{"/c", "/a", "/b"} {
		r.Put(Entry{ID: ID(p), RealPath: p})
	}
	got := r.List()
	want := []string{"/a", "/b", "/c"}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i, e := range got {
		if e.RealPath != want[i] {
			t.Fatalf("List()[%d].RealPath = %q, want %q", i, e.RealPath, want[i])
		}
	}
}
