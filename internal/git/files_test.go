package git

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
)

func TestFiles(t *testing.T) {
	dir, r := newRepo(t)
	write(t, dir, "b.md", "x\n")
	write(t, dir, ".gitignore", "ignored/\n")
	write(t, dir, "ignored/y.txt", "y\n")
	write(t, dir, "node_modules/x/index.js", "x\n")
	files, err := r.Files()
	if err != nil {
		t.Fatal(err)
	}
	// The tracked files and the untracked ones that are not ignored, a
	// directory's before its files, each by name. The tree shows the rest:
	// this list is the filter's.
	want := []string{"node_modules/x/index.js", "src/b.go", ".gitignore", "a.txt", "b.md"}
	if !slices.Equal(files, want) {
		t.Fatalf("files %v, want %v", files, want)
	}
}

func TestIgnored(t *testing.T) {
	dir, r := newRepo(t)
	write(t, dir, ".gitignore", "ignored/\nsrc/\n*.log\n")
	write(t, dir, "ignored/y.txt", "y\n")
	write(t, dir, "app.log", "l\n")
	ignored := r.Ignored([]string{"ignored", "ignored/y.txt", "app.log", "src", "src/b.go", "a.txt", ".gitignore"})
	// The rules match the directory and everything under it, and a file of
	// a kind they name.
	for _, p := range []string{"ignored", "ignored/y.txt", "app.log"} {
		if !ignored[p] {
			t.Errorf("%s is not ignored: %v", p, ignored)
		}
	}
	// The index's files are not ignored, whatever the rules say.
	for _, p := range []string{"src", "src/b.go", "a.txt", ".gitignore"} {
		if ignored[p] {
			t.Errorf("%s is ignored: %v", p, ignored)
		}
	}
}

func TestAbsPath(t *testing.T) {
	_, r := newRepo(t)
	for _, path := range []string{"", "/etc/passwd", "../secret", "a/../../secret", "src/../.."} {
		if _, err := r.AbsPath(path); err == nil {
			t.Errorf("AbsPath(%q) was allowed", path)
		}
	}
	abs, err := r.AbsPath("src/b.go")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(r.Root, "src", "b.go"); abs != want {
		t.Fatalf("AbsPath = %q, want %q", abs, want)
	}
}

func TestReadFile(t *testing.T) {
	_, r := newRepo(t)
	data, tooLarge, err := r.ReadFile("a.txt", 0)
	if err != nil || tooLarge {
		t.Fatalf("ReadFile: %v, tooLarge %v", err, tooLarge)
	}
	if want := "one\ntwo\nthree\n"; string(data) != want {
		t.Fatalf("ReadFile = %q, want %q", data, want)
	}
	if _, tooLarge, err := r.ReadFile("a.txt", 4); err != nil || !tooLarge {
		t.Fatalf("tooLarge = %v, %v", tooLarge, err)
	}
	if _, _, err := r.ReadFile("nope.txt", 0); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if _, _, err := r.ReadFile("src", 0); err == nil {
		t.Fatal("a directory was read")
	}
}
