package git

import (
	"path/filepath"
	"testing"

	"github.com/easyx-dev/godiff/internal/diff"
)

// submoduleRepo makes a parent with a committed submodule at sub, and
// returns the parent's directory and the submodule's: the submodule's own
// repository, which the parent checked out.
func submoduleRepo(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	src := filepath.Join(base, "src")
	write(t, src, "f.txt", "a\nb\nc\n")
	gitIn(t, src, "init", "-q", "-b", "main")
	gitIn(t, src, "config", "user.name", "T")
	gitIn(t, src, "config", "user.email", "t@example.com")
	gitIn(t, src, "add", ".")
	gitIn(t, src, "commit", "-q", "-m", "Init the submodule")

	dir := filepath.Join(base, "parent")
	write(t, dir, "top.txt", "top\n")
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "T")
	gitIn(t, dir, "config", "user.email", "t@example.com")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "Base")
	gitIn(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", src, "sub")
	gitIn(t, dir, "commit", "-q", "-m", "Add the submodule")
	return dir, filepath.Join(dir, "sub")
}

// findFile returns the change of path, nil when there is none.
func findFile(files []*diff.File, path string) *diff.File {
	for _, f := range files {
		if f.Path == path {
			return f
		}
	}
	return nil
}

func TestSubmoduleUntracked(t *testing.T) {
	dir, sub := submoduleRepo(t)
	write(t, sub, "u1.txt", "one\n")
	write(t, sub, "d/u2.txt", "two\n")
	write(t, sub, "node_modules/x/index.js", "x\n")
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.WorkingTree(Options{})
	if err != nil {
		t.Fatal(err)
	}
	entry := findFile(files, "sub")
	if entry == nil || !entry.Submodule {
		t.Fatalf("no entry for the submodule: %v", paths(files))
	}
	if !entry.SubDirty || entry.SubOld != "" || entry.SubNew != "" {
		t.Errorf("entry %+v", entry)
	}
	one := findFile(files, "sub/u1.txt")
	if one == nil || one.NestedIn != "sub" || one.Status != diff.Untracked {
		t.Fatalf("sub/u1.txt %+v", one)
	}
	if one.Additions != 1 || one.Deletions != 0 {
		t.Errorf("counts +%d -%d", one.Additions, one.Deletions)
	}
	if two := findFile(files, "sub/d/u2.txt"); two == nil || two.NestedIn != "sub" {
		t.Errorf("sub/d/u2.txt %+v", two)
	}
	// A directory of dependencies shows as one collapsed row.
	if nm := findFile(files, "sub/node_modules"); nm == nil || !nm.UntrackedDir || nm.NestedIn != "sub" {
		t.Errorf("sub/node_modules %+v", nm)
	}
	if findFile(files, "sub/node_modules/x/index.js") != nil {
		t.Errorf("the files of node_modules are listed: %v", paths(files))
	}
}

func TestSubmoduleUntrackedWithChange(t *testing.T) {
	dir, sub := submoduleRepo(t)
	write(t, sub, "f.txt", "a\nB\nc\n")
	write(t, sub, "u.txt", "new\n")
	write(t, dir, "top.txt", "top again\n")
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.WorkingTree(Options{})
	if err != nil {
		t.Fatal(err)
	}
	entry := findFile(files, "sub")
	if entry == nil || !entry.Submodule || !entry.SubDirty {
		t.Fatalf("entry %+v", entry)
	}
	// git named the submodule: no second entry is made.
	n := 0
	for _, f := range files {
		if f.Submodule {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d submodule entries: %v", n, paths(files))
	}
	if f := findFile(files, "sub/f.txt"); f == nil || f.NestedIn != "sub" {
		t.Errorf("sub/f.txt %+v", f)
	}
	if f := findFile(files, "sub/u.txt"); f == nil || f.NestedIn != "sub" || f.Status != diff.Untracked {
		t.Errorf("sub/u.txt %+v", f)
	}
}

// TestSubmoduleUntrackedNested covers a submodule inside a submodule whose
// only change is untracked content: the entry of each holding it is made,
// and each is held by the one holding it.
func TestSubmoduleUntrackedNested(t *testing.T) {
	base := t.TempDir()
	leaf := filepath.Join(base, "leaf")
	write(t, leaf, "l.txt", "leaf\n")
	gitIn(t, leaf, "init", "-q", "-b", "main")
	gitIn(t, leaf, "config", "user.name", "T")
	gitIn(t, leaf, "config", "user.email", "t@example.com")
	gitIn(t, leaf, "add", ".")
	gitIn(t, leaf, "commit", "-q", "-m", "Leaf")

	mid := filepath.Join(base, "mid")
	write(t, mid, "m.txt", "mid\n")
	gitIn(t, mid, "init", "-q", "-b", "main")
	gitIn(t, mid, "config", "user.name", "T")
	gitIn(t, mid, "config", "user.email", "t@example.com")
	gitIn(t, mid, "add", ".")
	gitIn(t, mid, "commit", "-q", "-m", "Mid")
	gitIn(t, mid, "-c", "protocol.file.allow=always", "submodule", "add", "-q", leaf, "leaf")
	gitIn(t, mid, "commit", "-q", "-m", "Add the leaf")

	top := filepath.Join(base, "top")
	write(t, top, "t.txt", "top\n")
	gitIn(t, top, "init", "-q", "-b", "main")
	gitIn(t, top, "config", "user.name", "T")
	gitIn(t, top, "config", "user.email", "t@example.com")
	gitIn(t, top, "add", ".")
	gitIn(t, top, "commit", "-q", "-m", "Top")
	gitIn(t, top, "-c", "protocol.file.allow=always", "submodule", "add", "-q", mid, "mid")
	gitIn(t, top, "commit", "-q", "-m", "Add the mid")
	gitIn(t, top, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "--recursive", "-q")

	write(t, filepath.Join(top, "mid", "leaf"), "u.txt", "new\n")
	r, err := Open(top)
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.WorkingTree(Options{})
	if err != nil {
		t.Fatal(err)
	}
	midEntry := findFile(files, "mid")
	if midEntry == nil || !midEntry.Submodule || midEntry.NestedIn != "" {
		t.Fatalf("mid entry %+v: %v", midEntry, paths(files))
	}
	leafEntry := findFile(files, "mid/leaf")
	if leafEntry == nil || !leafEntry.Submodule || leafEntry.NestedIn != "mid" {
		t.Fatalf("mid/leaf entry %+v: %v", leafEntry, paths(files))
	}
	u := findFile(files, "mid/leaf/u.txt")
	if u == nil || u.NestedIn != "mid/leaf" || u.Status != diff.Untracked {
		t.Fatalf("mid/leaf/u.txt %+v", u)
	}
}

func paths(files []*diff.File) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}
