package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// manyFilesRepo is a repository with enough rows to scroll the surface:
// forty new files under many/.
func manyFilesRepo(t *testing.T) string {
	t.Helper()
	dir := testRepo(t)
	for i := range 40 {
		writeFile(t, dir, fmt.Sprintf("many/f%02d.txt", i), strings.Repeat("line\n", 30))
	}
	return dir
}

// anchorAt returns the identity of the line at the top of the surface:
// its file, and its numbers on each side.
func anchorAt(w *window) string {
	first, last := w.diffListEl.Visible()
	if last < first {
		return ""
	}
	for i := max(first, 0); i <= last && i < len(w.rows); i++ {
		r := &w.rows[i]
		if r.kind == rowCommit || r.kind == rowGroup || int(r.file) >= len(w.files) {
			continue
		}
		f := w.files[r.file]
		if r.kind == rowLine {
			old, new := rowNumbers(r, f)
			if old != 0 || new != 0 {
				return fmt.Sprintf("%s:%d:%d", f.Path, old, new)
			}
		}
		return f.Path
	}
	return ""
}

func TestAutoRefreshOnChange(t *testing.T) {
	oldQuiet, oldMost, oldStep := settleQuiet, settleMost, settleStep
	settleQuiet, settleMost, settleStep = 20*time.Millisecond, 200*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { settleQuiet, settleMost, settleStep = oldQuiet, oldMost, oldStep })

	dir := testRepo(t)
	w, _ := newTestWindow(t, dir)
	before := w.signature

	writeFile(t, dir, "main.go", strings.Replace(mainGo, `"Hello, " + name`, `"Hey, " + name`, 1))
	w.checkChanges(nil)

	if w.signature == before {
		t.Error("the reload kept the old signature")
	}
	var main *fileState
	for _, f := range w.files {
		if f.Path == "main.go" {
			main = f
		}
	}
	if main == nil {
		t.Fatal("no main.go")
	}
	if !main.loaded || !strings.Contains(strings.Join(main.newLines, "\n"), "Hey, ") {
		t.Errorf("main.go did not reload: %+v", main.newLines)
	}
	if !w.reloaded["main.go"] {
		t.Errorf("main.go not marked reloaded: %v", w.reloaded)
	}
}

func TestRefreshKeepsPlace(t *testing.T) {
	dir := manyFilesRepo(t)
	w, tt := newTestWindow(t, dir)
	x, y := float32(700), float32(500)
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 1500)
	tt.Frame()
	tt.Frame()
	before := anchorAt(w)
	if before == "" || !strings.HasPrefix(before, "many/") {
		t.Fatalf("not scrolled into many/: %q", before)
	}

	// A file above the place grows, moving every row below it down.
	writeFile(t, dir, "docs/long.txt", "changed\n"+strings.Repeat("line new\n", 200))
	w.refresh()
	tt.Frame()
	tt.Frame()
	after := anchorAt(w)
	beforePath, beforeLine, _ := splitAnchor(before)
	afterPath, afterLine, _ := splitAnchor(after)
	if afterPath != beforePath {
		t.Errorf("left the file: %q -> %q", before, after)
	}
	// The list shows a couple of rows beyond its view, so the place is
	// measured a row or two off, not lost.
	if d := beforeLine - afterLine; d < -3 || d > 3 {
		t.Errorf("place moved: %q -> %q", before, after)
	}
	if first, _ := w.diffListEl.Visible(); first == 0 {
		t.Errorf("jumped to the top")
	}
	// A reload with nothing changed keeps the place exactly.
	steady := anchorAt(w)
	w.refresh()
	tt.Frame()
	tt.Frame()
	if got := anchorAt(w); got != steady {
		t.Errorf("a no-op reload moved the place: %q -> %q", steady, got)
	}
}

// splitAnchor splits a place into its file and its line number.
func splitAnchor(a string) (string, int, bool) {
	path, rest, _ := strings.Cut(a, ":")
	if rest == "" {
		return path, 0, false
	}
	new, _, _ := strings.Cut(rest, ":")
	n := 0
	for _, r := range new {
		if r < '0' || r > '9' {
			return path, 0, false
		}
		n = n*10 + int(r-'0')
	}
	return path, n, true
}

func TestRefreshKeepsPlaceWhenTheFileChanges(t *testing.T) {
	dir := manyFilesRepo(t)
	w, tt := newTestWindow(t, dir)
	x, y := float32(700), float32(500)
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 1500)
	tt.Frame()
	tt.Frame()
	before := anchorAt(w)
	if before == "" || !strings.HasPrefix(before, "many/") {
		t.Fatalf("not scrolled into many/: %q", before)
	}
	// The file at the top of the surface changes: its own lines are new.
	file, _, _ := strings.Cut(before, ":")
	writeFile(t, dir, file, "changed\n"+strings.Repeat("line\n", 30))
	w.refresh()
	tt.Frame()
	tt.Frame()
	after := anchorAt(w)
	if after == "" {
		t.Fatal("the review is empty")
	}
	if path, _, _ := strings.Cut(after, ":"); path != file {
		t.Errorf("left the file: %q -> %q", before, after)
	}
	if first, _ := w.diffListEl.Visible(); first == 0 {
		t.Errorf("jumped to the top")
	}
}

// TestFindFieldNarrow checks the toolbar at the narrowest window: the
// find field gives up width rather than push the controls out of it.
func TestFindFieldNarrow(t *testing.T) {
	w, _ := newTestWindow(t, testRepo(t))
	tt := ui.NewTester(w.view, 720, 420)
	w.finding, w.query, w.matchesFor = true, "hi", "\x00"
	w.findingV.Set(true)
	w.queryV.Set("hi")
	tt.Frame()
	tt.Frame()
	for _, name := range []string{"Refresh changes (⌘R)", "Group Files", "Diff layout"} {
		box, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%s not built", name)
		}
		if box.X+box.W > 720 {
			t.Errorf("%s runs out of the window: %.0f..%.0f", name, box.X, box.X+box.W)
		}
	}
}

func TestRefreshButtonInToolbar(t *testing.T) {
	dir := testRepo(t)
	w, tt := newTestWindow(t, dir)
	if _, ok := tt.Find("Refresh changes (⌘R)"); !ok {
		t.Fatalf("no refresh button; texts %q", tt.Texts())
	}
	writeFile(t, dir, "src/new.go", "package src\n\n// New is newer.\nfunc New() {}\n")
	if err := tt.Click("Refresh changes (⌘R)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	for _, f := range w.files {
		if f.Path == "src/new.go" && !strings.Contains(strings.Join(f.newLines, "\n"), "newer") {
			t.Errorf("the refresh did not reload src/new.go: %q", f.newLines)
		}
	}
}

func TestFindInToolbar(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	if err := tt.Click("Find in diffs (⌘F)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.finding {
		t.Fatal("the find field did not open")
	}
	tt.Type("hi")
	tt.Frame()
	tt.Frame()
	if len(w.matches) != 1 {
		t.Fatalf("matches %+v for %q", w.matches, w.query)
	}
	if !tt.HasText("1/1") {
		t.Errorf("no match count in the toolbar; texts %q", tt.Texts())
	}
	snapshot(t, tt, "find-header")
	// The next and previous buttons move the match round.
	if err := tt.Click("Next match"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.match != 0 {
		t.Errorf("match %d", w.match)
	}
	// Escape closes the field and shows every file again.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.finding || w.query != "" {
		t.Errorf("finding %v, query %q", w.finding, w.query)
	}
	if !tt.HasText("new.go") {
		t.Error("the files hidden by the find did not return")
	}
}
