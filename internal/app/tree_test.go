package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestChangesTreeCopyPaths: a file's row and a directory's of the changes'
// tree copy their path, relative to the repository's root, or absolute.
func TestChangesTreeCopyPaths(t *testing.T) {
	dir := testRepo(t)
	w, _ := newTestWindow(t, dir)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10)).Children(func() { w.fileTree() })
	}, 300, 600)
	if err := tt.RightClick("main.go"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if !slices.Contains(menu, fileManagerLabel()) || !slices.Contains(menu, locales.CopyRelativePath()) || !slices.Contains(menu, locales.CopyAbsolutePath()) {
		t.Fatalf("menu %q", menu)
	}
	if err := tt.ChooseMenuItem(locales.CopyRelativePath()); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "main.go" {
		t.Errorf("relative path %q, want main.go", got)
	}
	if err := tt.RightClick("docs"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.CopyAbsolutePath()); err != nil {
		t.Fatal(err)
	}
	// The path git reports resolves the temporary directory's symlink.
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Clipboard(), filepath.Join(root, "docs"); got != want {
		t.Errorf("absolute path %q, want %q", got, want)
	}
}

// TestFilesTreeCopyPaths: the work tree's tree copies a file's path the
// same ways.
func TestFilesTreeCopyPaths(t *testing.T) {
	dir := testRepo(t)
	w, _ := newTestWindow(t, dir)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10)).Children(func() { w.filesSidebar() })
	}, 320, 700)
	tt.Frame() // the tree loads in the background
	tt.Frame()
	if err := tt.RightClick("main.go"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.CopyAbsolutePath()); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Clipboard(), filepath.Join(root, "main.go"); got != want {
		t.Errorf("absolute path %q, want %q", got, want)
	}
}
