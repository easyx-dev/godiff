package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSwitchSourceOnFilesTab(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	w.tab = 0
	tt.Frame()
	hash, err := w.repo.Resolve("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	// Frames run while the commit's files load: the tree must not show
	// the files of the work tree, gone.
	w.hold = true
	w.setSource(source{kind: sourceCommit, ref: hash})
	tt.Frame()
	tt.Frame()
	// The commit shows at once, its message from the history, before its
	// changes load.
	if w.source.kind != sourceCommit || tt.HasText("new.go") || !tt.HasText("First commit") {
		t.Errorf("source %+v, texts %q", w.source, tt.Texts())
	}
	for _, label := range []string{"Changes", "Changed files"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("loading kept %s from the previous source", label)
		}
	}
	w.hold = false
	for len(w.held) > 0 {
		fn := w.held[0]
		w.held = w.held[1:]
		fn()
	}
	tt.Frame()
	if len(w.files) != 3 || !tt.HasText("main.go") || tt.HasText("new.go") {
		t.Errorf("files %d", len(w.files))
	}
	// Its first files came colored, with their contents.
	for _, f := range w.files {
		if !f.loaded {
			t.Errorf("%s not loaded", f.Path)
		}
	}
}

func TestSwitchSourceStartsAtTheTop(t *testing.T) {
	dir := testRepo(t)
	long := func(word string) string {
		var b strings.Builder
		for i := range 300 {
			fmt.Fprintf(&b, "%s %d\n", word, i)
		}
		return b.String()
	}
	writeFile(t, dir, "a.txt", long("a"))
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "A")
	writeFile(t, dir, "b.txt", long("b"))
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "B")
	w, tt := newTestWindow(t, dir)
	resolve := func(ref string) string {
		hash, err := w.repo.Resolve(ref)
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
	w.setSource(source{kind: sourceCommit, ref: resolve("HEAD")})
	tt.Frame()
	for range 20 {
		tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 120)
	}
	if first, _ := w.diffListEl.Visible(); first < 50 {
		t.Fatalf("scrolled to row %d only", first)
	}
	// Another commit, whose changes load while frames run, shows from the
	// top, not where the last one was scrolled to.
	w.hold = true
	w.setSource(source{kind: sourceCommit, ref: resolve("HEAD~1")})
	tt.Frame()
	w.hold = false
	for len(w.held) > 0 {
		fn := w.held[0]
		w.held = w.held[1:]
		fn()
	}
	tt.Frame()
	if first, _ := w.diffListEl.Visible(); first != 0 {
		t.Errorf("the other commit shows row %d of %d first", first, len(w.rows))
	}
}

// TestCaptureSetupUnified: the capture's unified setup shows the unified
// layout, as the setting does.
func TestCaptureSetupUnified(t *testing.T) {
	w, _ := newTestWindow(t, testRepo(t))
	orig := w.settings
	defer w.applySettings(orig)
	w.debugSetup("unified")
	if w.split() {
		t.Fatal("the unified setup kept the split layout")
	}
}
