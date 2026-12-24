package app

import (
	"image/color"
	"testing"

	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestTopBarsFollowTheWindowTitleBar: the bars along the top take the
// room the window controls take, and shrink to 40 in full screen, where
// they hide, so the strip that comes down with the menu bar shows the bars
// themselves.
func TestTopBarsFollowTheWindowTitleBar(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	if w.tab != 0 {
		t.Fatalf("the sidebar shows tab %d", w.tab)
	}
	// The filter waits below the bar, so it moves as the bar does.
	field := func() float32 {
		t.Helper()
		r, ok := tt.Find(locales.FilterFiles())
		if !ok {
			t.Fatalf("no filter in %q", tt.Texts())
		}
		return r.Y
	}
	tt.SetTitleBar(ui.TitleBar{Height: 52, Left: 79})
	tt.Frame()
	windowed := field()
	tt.SetTitleBar(ui.TitleBar{Height: 30})
	tt.Frame()
	short := field()
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if full := field(); windowed-short != 12 || short != full {
		t.Fatalf("the filter sits at %v windowed, %v in a bar of 30 and %v in full screen, want 12 apart and 40 at least", windowed, short, full)
	}
}

func TestFileTreeSelectsOnPressFromOutsideSidebar(t *testing.T) {
	w, _ := newTestWindow(t, testRepo(t))
	w.treeSel = "f:main.go"
	w.treeSelV.Set("f:main.go")
	draft := ui.NewSignal("")
	var accent s.Color
	tt := ui.NewTester(func() {
		accent = ui.Current().Theme().Accent
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Text(func() string { return "Selected " + w.treeSelV.Get() })
			w.fileTree()
			ui.TextInput(draft).Label("Editor")
		})
	}, 300, 500)
	if err := tt.Click("Editor"); err != nil {
		t.Fatal(err)
	}
	old, ok := tt.Find("main.go")
	if !ok {
		t.Fatal("the selected file row is missing")
	}
	r, ok := tt.Find("old.txt")
	if !ok {
		t.Fatal("the file row is missing")
	}
	tt.Press(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0)
	if w.treeSel != "f:old.txt" || !tt.HasText("Selected f:old.txt") {
		t.Fatalf("selected %q, frame %q", w.treeSel, tt.Texts())
	}
	if !tt.Focused("Changed files") {
		t.Fatal("the file tree did not take focus on press")
	}
	pixel := func(r ui.Rect) color.RGBA {
		return tt.Image().RGBAAt(int(r.X+r.W-4), int(r.Y+r.H/2))
	}
	want := color.RGBA{R: accent.R, G: accent.G, B: accent.B, A: 255}
	if pixel(old) == want || pixel(r) != want {
		t.Fatalf("old fill %v, new fill %v, want only the new file to have %v", pixel(old), pixel(r), want)
	}
	tt.Release(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if w.treeSel != "f:old.txt" {
		t.Fatal("release changed the selection again")
	}
}

func TestFileTreeDirectoryDisclosureWaitsForRelease(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	r, ok := tt.Find("docs")
	if !ok {
		t.Fatal("the directory row is missing")
	}
	tt.Press(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0)
	if w.treeSel != "d:docs" || w.closedDirs["d:docs"] {
		t.Fatal("press should select the directory and keep it open")
	}
	tt.Release(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if !w.closedDirs["d:docs"] {
		t.Fatal("release did not close the directory")
	}
}

func TestHistorySelectsOnPressFromOutsideSidebar(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	w.setTab(1)
	tt.Frame()
	if err := tt.Click("Filter history"); err != nil {
		t.Fatal(err)
	}
	r, ok := tt.Find("First commit")
	if !ok {
		t.Fatal("the commit row is missing")
	}
	tt.Press(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0)
	if w.source.kind != sourceCommit || w.commit == nil || w.commit.Subject != "First commit" {
		t.Fatalf("press did not select the commit: %+v", w.source)
	}
	if !tt.Focused("History") {
		t.Fatal("the history did not take focus on press")
	}
	tt.Release(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}

// TestFileTreeCountsZeroAndColors: a row of the changes' tree shows only
// the counts that are not zero — src/new.go added "+4" and no "-0", old.txt
// removed "-1" and no "+0" — each in the color of the lines it counts.
func TestFileTreeCountsZeroAndColors(t *testing.T) {
	w, _ := newTestWindow(t, testRepo(t))
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10)).Children(func() { w.fileTree() })
	}, 300, 600)
	for _, text := range []string{"+4", "-1"} {
		if !tt.HasText(text) {
			t.Errorf("no %q in %q", text, tt.Texts())
		}
	}
	for _, text := range []string{"+0", "-0"} {
		if tt.HasText(text) {
			t.Errorf("the tree shows %q", text)
		}
	}
	// The counts are drawn over a background with no hue of its own, so a
	// pixel leaning to one channel is a glyph of that color.
	check := func(text string, red bool) {
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("no %q to color", text)
		}
		found := false
		img := tt.Image()
		for y := int(r.Y); y < int(r.Y+r.H) && !found; y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				c := img.RGBAAt(x, y)
				if red && int(c.R) > int(c.G)+20 && int(c.R) > int(c.B)+20 {
					found = true
				}
				if !red && int(c.G) > int(c.R)+20 && int(c.G) > int(c.B)+20 {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("%q is not drawn in its color", text)
		}
	}
	check("+4", false)
	check("-1", true)
}

// TestChangesFilterNarrowsTheReview: the filter of the changes' tab narrows
// the tree, the review and the total to the files that match.
func TestChangesFilterNarrowsTheReview(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	if err := tt.Click(locales.FilterFiles()); err != nil {
		t.Fatal(err)
	}
	tt.Type("main")
	tt.Frame()
	if w.filter != "main" {
		t.Fatalf("filter %q", w.filter)
	}
	if !tt.HasText("main.go") || tt.HasText("old.txt") || tt.HasText("new.go") {
		t.Errorf("the filter did not narrow the tree: %q", tt.Texts())
	}
	if len(w.treeRowsV.Peek()) != 1 || len(w.rowsV.Peek()) == 0 {
		t.Errorf("tree rows %d, review rows %d", len(w.treeRowsV.Peek()), len(w.rowsV.Peek()))
	}
	// The total follows the files that show.
	if !tt.HasText("+1") {
		t.Errorf("the total did not follow the filter: %q", tt.Texts())
	}
}

// TestTabControlSyncsTheModel: the tab control writes the tab signal, and
// the model's tab follows it, as the commands that read it expect.
func TestTabControlSyncsTheModel(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	tt.Frame()
	if err := tt.Click(locales.FilesTab()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.tabV.Peek() != 2 || w.tab != 2 {
		t.Fatalf("tab signal %d, model %d", w.tabV.Peek(), w.tab)
	}
	// The filter asked for is the tab shown's: the files', not the changes'.
	w.focusFilter()
	tt.Frame()
	if w.tabV.Peek() != 2 {
		t.Errorf("focusing the filter switched to tab %d", w.tabV.Peek())
	}
	if !tt.Focused(locales.FilterFiles()) {
		t.Error("the files' filter did not take the focus")
	}
}

// TestSidebarFooterFollowsTheLoad: the total of the changes and the Commit
// button come as the files load, after the window's first frame, and
// leave the tabs that do not show them.
func TestSidebarFooterFollowsTheLoad(t *testing.T) {
	repo, err := git.Open(testRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	w := newWindow(repo, source{})
	w.settings = cfg.Get()
	w.sidebarShown, w.sidebarWidth = true, sidebarDefault
	w.sidebarShownV.Set(true)
	w.sidebarWidthV.Set(sidebarDefault)
	tt := ui.NewTester(w.view, 1280, 860)
	tt.Frame()
	if tt.HasText(locales.SidebarTotal()) || tt.HasText(locales.CommitTitle()) {
		t.Fatalf("the footer shows before the files loaded: %q", tt.Texts())
	}
	w.load()
	w.loadHistory()
	tt.Frame()
	if !tt.HasText(locales.SidebarTotal()) || !tt.HasText(locales.CommitTitle()) {
		t.Errorf("the footer did not follow the load: %q", tt.Texts())
	}
	if err := tt.Click(locales.HistoryTab()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(locales.SidebarTotal()) || tt.HasText(locales.CommitTitle()) {
		t.Errorf("the footer stayed on the history tab: %q", tt.Texts())
	}
}
