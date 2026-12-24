package app

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo/ui"
)

// TestFilterCap: a query matches most of a repository, and the tree keeps
// the first of them, counting them all.
func TestFilterCap(t *testing.T) {
	paths := make([]string, filesFilterMax+10)
	for i := range paths {
		paths[i] = fmt.Sprintf("file%04d.txt", i)
	}
	matched, total := matchFiles(paths, "file", filesFilterMax)
	if total != len(paths) || len(matched) != filesFilterMax {
		t.Fatalf("matched %d of %d, want %d of %d", len(matched), total, filesFilterMax, len(paths))
	}
	if matched[0] != paths[0] || matched[len(matched)-1] != paths[filesFilterMax-1] {
		t.Errorf("matchFiles kept %q..%q", matched[0], matched[len(matched)-1])
	}
}

// TestReloadFile: the viewer reads the file it shows again as the work
// tree changes, and leaves what did not change alone, the source editor's
// place included.
func TestReloadFile(t *testing.T) {
	dir := testRepo(t)
	writeFile(t, dir, "notes.md", "# One\n\nfirst.\n")
	w, tt := newTestWindow(t, dir)
	w.setTab(2)
	w.setSidebarShown(true)
	tt.Frame()
	w.openFile("notes.md")
	tt.Frame()
	if got := string(w.browse.data); got != "# One\n\nfirst.\n" {
		t.Fatalf("data %q", got)
	}
	w.browse.source = true
	w.publishFileBody()
	tt.Frame()
	ed := w.browse.editor
	if ed == nil || !strings.Contains(ed.Buffer.String(), "One") {
		t.Fatalf("editor %v", ed)
	}
	// Nothing changed: the editor stays as it was.
	w.reloadFile()
	tt.Frame()
	if w.browse.editor != ed || !strings.Contains(ed.Buffer.String(), "One") {
		t.Error("a reload the file did not need rebuilt the editor")
	}
	// The file changed: the source editor holds what it holds now, in the
	// same editor, and the preview renders it.
	writeFile(t, dir, "notes.md", "# Two\n\nsecond.\n")
	w.reloadFile()
	tt.Frame()
	if w.browse.editor != ed || !strings.Contains(ed.Buffer.String(), "Two") {
		t.Errorf("the change did not show: %q", ed.Buffer.String())
	}
	w.browse.source = false
	w.publishFileBody()
	tt.Frame()
	if !tt.HasText("Two") {
		t.Errorf("the preview did not render the change: %q", tt.Texts())
	}
}

// TestFilesTab drives the Files tab: the tree of the whole work tree, and
// the viewer reading each kind of file.
func TestFilesTab(t *testing.T) {
	dir := testRepo(t)
	writeFile(t, dir, "README.md", "# Godiff\n\nA **native** diff viewer for reviewing Git changes.\n\n## Features\n\n- Review local changes, `staged` and unstaged\n- Split and unified diffs\n- A file tree with change counts\n\n```go\nfunc greet(name string) string {\n\treturn \"Hello, \" + name\n}\n```\n\n| Kind | Preview |\n| --- | --- |\n| Markdown | rendered |\n| HTML | web view |\n\nSee the [docs](https://mygo.egoist.dev/).\n")
	writeFile(t, dir, "page.html", "<html><body><p>hi there</p></body></html>\n")
	writeFile(t, dir, "logo.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`+"\n")
	writeFile(t, dir, "logo.png", pngOf(t, 32, 24, color.NRGBA{20, 120, 220, 255}))
	writeFile(t, dir, "blob.bin", "\x00\x01\x02")
	writeFile(t, dir, "big.txt", strings.Repeat("x", maxContent+1))
	// Ignored files are the work tree's too: the tree shows them.
	writeFile(t, dir, ".gitignore", "ignored/\n")
	writeFile(t, dir, "ignored/secret.txt", "hidden\n")

	w, tt := newTestWindow(t, dir)
	w.setTab(2)
	w.setSidebarShown(true)
	tt.Frame()
	tt.Frame()
	// The tree lists the work tree, changed files beside the others, the
	// ignored ones included.
	for _, want := range []string{"README.md", "page.html", "logo.svg", "logo.png", "blob.bin", "big.txt", "main.go", "docs", "src", "ignored"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	for _, e := range w.treeEntries("") {
		if e.name == ".git" {
			t.Error(".git is in the tree")
		}
	}
	// Opening a directory shows the files it holds, ignored ones too.
	if box, ok := tt.Find("ignored"); ok {
		tt.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
		tt.Frame()
		if !w.browse.open["ignored"] {
			t.Error("ignored did not open")
		}
		if !tt.HasText("secret.txt") {
			t.Errorf("ignored did not show its files: %q", tt.Texts())
		}
	} else {
		t.Error("no ignored row")
	}
	// Git's ignore rules dim what they match, the directory and its files.
	for _, p := range []string{"ignored", "ignored/secret.txt"} {
		if !w.browse.ignored[p] {
			t.Errorf("%s is not ignored: %v", p, w.browse.ignored)
		}
	}
	if w.browse.ignored["README.md"] {
		t.Error("README.md is ignored")
	}
	// Opening a directory shows the files it holds.
	box, ok := tt.Find("docs")
	if !ok {
		t.Fatal("no docs row")
	}
	tt.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	tt.Frame()
	if !w.browse.open["docs"] {
		t.Error("docs did not open")
	}
	if !tt.HasText("long.txt") {
		t.Errorf("docs did not show its files: %q", tt.Texts())
	}
	// Choosing a file in the tree shows it.
	if err := tt.Click("README.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.browse.filePath != "README.md" {
		t.Fatalf("path %q", w.browse.filePath)
	}
	// Markdown is previewed as it reads.
	if w.browse.data == nil || w.browse.binary {
		t.Fatalf("markdown: data %v, binary %v", w.browse.data != nil, w.browse.binary)
	}
	if !tt.HasText("Godiff") {
		t.Errorf("markdown did not render: %q", tt.Texts())
	}
	snapshot(t, tt, "files-markdown")
	tt.SetDark(true)
	tt.Frame()
	snapshot(t, tt, "files-markdown-dark")
	tt.SetDark(false)
	tt.Frame()
	// Its source is the text itself, in the read-only editor.
	w.browse.source = true
	w.publishFileBody()
	tt.Frame()
	if st := w.browse.editor; st == nil || !strings.Contains(st.Buffer.String(), "Hello") {
		t.Fatalf("source editor %v", st)
	}
	snapshot(t, tt, "files-source")
	w.browse.source = false
	w.publishFileBody()
	// A picture is decoded and shown.
	w.openFile("logo.png")
	tt.Frame()
	if w.browse.image == nil {
		t.Error("picture not decoded")
	}
	// HTML and SVG are the system web view's, which a tester has none of.
	if kind := viewKindOf("page.html"); kind != viewWeb {
		t.Errorf("html kind %v", kind)
	}
	if kind := viewKindOf("logo.svg"); kind != viewWeb {
		t.Errorf("svg kind %v", kind)
	}
	w.openFile("page.html")
	tt.Frame()
	if w.browse.data == nil || w.browse.tooBig {
		t.Errorf("html: data %v, too large %v", w.browse.data != nil, w.browse.tooBig)
	}
	if !tt.HasText(locales.NotePreviewUnavailable()) {
		t.Errorf("no note that the preview is unavailable: %q", tt.Texts())
	}
	// A binary file says so rather than showing its bytes.
	w.openFile("blob.bin")
	tt.Frame()
	if !w.browse.binary {
		t.Error("binary not detected")
	}
	if !tt.HasText(locales.NoteFileBinary()) {
		t.Errorf("no binary note: %q", tt.Texts())
	}
	// A file over the limit is not read.
	w.openFile("big.txt")
	tt.Frame()
	if !w.browse.tooBig || w.browse.data != nil {
		t.Errorf("big: too large %v, data %v", w.browse.tooBig, w.browse.data != nil)
	}
	// A tracked file gone from the work tree is not found, and one that
	// comes back is read again.
	w.openFile("old.txt")
	tt.Frame()
	if !w.browse.missing {
		t.Error("missing not detected")
	}
	writeFile(t, dir, "old.txt", "back\n")
	w.openFile("old.txt")
	tt.Frame()
	if w.browse.missing || string(w.browse.data) != "back\n" {
		t.Errorf("old.txt: missing %v, data %q", w.browse.missing, w.browse.data)
	}
	// The filter keeps the files that match and their directories.
	w.browse.filter = "README"
	w.browse.filterV.Set("README")
	w.filterFiles()
	w.publishBrowse()
	tt.Frame()
	if !tt.HasText("README.md") {
		t.Errorf("filter hid the file: %q", tt.Texts())
	}
	if tt.HasText("logo.png") {
		t.Errorf("filter kept another file: %q", tt.Texts())
	}
	if !tt.HasText(locales.FilesMatches(1)) {
		t.Errorf("no match count: %q", tt.Texts())
	}
	snapshot(t, tt, "files-filter")
}

// TestShowFile: showing a file opens the Files tab on the directories
// holding it, shows it in the viewer and chooses its row.
func TestShowFile(t *testing.T) {
	dir := testRepo(t)
	w, tt := newTestWindow(t, dir)
	w.showFile("docs/long.txt")
	tt.Frame()
	tt.Frame()
	if w.tab != 2 || !w.sidebarShown {
		t.Fatalf("tab %d, sidebar %v", w.tab, w.sidebarShown)
	}
	if w.browse.filePath != "docs/long.txt" {
		t.Fatalf("file %q", w.browse.filePath)
	}
	if !w.browse.open["docs"] {
		t.Error("docs is not open")
	}
	if w.browse.sel != "docs/long.txt" {
		t.Errorf("chosen %q", w.browse.sel)
	}
	if w.browse.data == nil {
		t.Error("the file is not read")
	}
	if !tt.HasText("long.txt") {
		t.Errorf("the tree does not show docs/long.txt: %q", tt.Texts())
	}
}

// TestShowFileWaitsForRoot: the directory holding the file may be read
// before the tree's root is: the row is chosen once the root comes, not
// given up when the row does not show yet.
func TestShowFileWaitsForRoot(t *testing.T) {
	dir := testRepo(t)
	w, tt := newTestWindow(t, dir)
	w.hold = true
	w.showFile("docs/long.txt")
	run := func(n int) {
		t.Helper()
		for i := 0; i < n && len(w.held) > 0; i++ {
			fn := w.held[0]
			w.held = w.held[1:]
			fn()
		}
	}
	// Only docs is read first: its entries hold the file, whose row still
	// waits on the root.
	run(1)
	if w.browse.pending != "docs/long.txt" {
		t.Fatalf("pending %q after the directory read", w.browse.pending)
	}
	if w.browse.sel != "" {
		t.Fatalf("chosen %q before the root is read", w.browse.sel)
	}
	w.hold = false
	run(len(w.held))
	tt.Frame()
	tt.Frame()
	if w.browse.sel != "docs/long.txt" || w.browse.pending != "" {
		t.Errorf("chosen %q, pending %q", w.browse.sel, w.browse.pending)
	}
}

// TestOpenFileTo: a file opens its repository in a frame, with the file
// shown, and one already open brings its tab to the front.
func TestOpenFileTo(t *testing.T) {
	dir := testRepo(t)
	f, tt := newTestFrame(t, dir)
	if err := openFileTo(f, filepath.Join(dir, "docs", "long.txt")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	p := f.currentProject()
	if p == nil || p.browse.filePath != "docs/long.txt" || p.tab != 2 {
		t.Fatalf("project %+v", p)
	}
	if len(f.projects) != 1 {
		t.Errorf("%d projects", len(f.projects))
	}
	if err := openFileTo(f, filepath.Join(dir, "main.go")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(f.projects) != 1 || f.currentProject().browse.filePath != "main.go" {
		t.Fatalf("projects %d, file %q", len(f.projects), f.currentProject().browse.filePath)
	}
}
