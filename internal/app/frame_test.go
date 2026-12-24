package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/easyx-dev/godiff/internal/config"
	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo/ui"
)

// newTestFrame opens a frame's state on projects, without a native window,
// loaded.
func newTestFrame(t *testing.T, dirs ...string) (*frame, *ui.Tester) {
	t.Helper()
	f := &frame{}
	f.init()
	for _, dir := range dirs {
		repo, err := git.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		w := newWindow(repo, source{})
		w.settings = config.DefaultSettings()
		w.sidebarShown, w.sidebarWidth = true, sidebarDefault
		w.sidebarShownV.Set(true)
		w.sidebarWidthV.Set(sidebarDefault)
		w.frame = f
		w.load()
		w.loadHistory()
		f.projects = append(f.projects, w)
	}
	if len(f.projects) > 0 {
		f.current = 0
	}
	f.publishTabs()
	tt := ui.NewTester(f.view, 1280, 860)
	tt.Frame()
	return f, tt
}

// TestProjectTabs: a frame shows a tab for each project, and the menu of a
// tab copies its path.
func TestProjectTabs(t *testing.T) {
	first := testRepo(t)
	second := testRepo(t)
	f, tt := newTestFrame(t, first, second)
	if len(f.projects) != 2 {
		t.Fatalf("projects: %d", len(f.projects))
	}
	one := filepath.Base(f.projects[0].repo.Root)
	two := filepath.Base(f.projects[1].repo.Root)
	if one == two {
		t.Fatalf("the repositories share the name %q", one)
	}
	if !tt.HasText(one) || !tt.HasText(two) {
		t.Fatalf("tabs %q and %q are not shown", one, two)
	}
	snapshot(t, tt, "frame-tabs")

	// The menu of the second tab, which the toolbar does not show yet,
	// copies the path of its project.
	if err := tt.RightClick(two); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, locales.TabCopyPath()) || !slices.Contains(menu, fileManagerLabel()) {
		t.Fatalf("menu %q", menu)
	}
	if err := tt.ChooseMenuItem(locales.TabCopyPath()); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != f.projects[1].repo.Root {
		t.Errorf("path %q, want %q", got, f.projects[1].repo.Root)
	}

	// A click on the second tab shows its project.
	if err := tt.Click(two); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if f.current != 1 {
		t.Fatalf("current: %d, want 1", f.current)
	}
	if os.Getenv("GODIFF_SNAPSHOTS") != "" {
		tt.SetDark(true)
		tt.Frame()
		snapshot(t, tt, "frame-tabs-dark")
		if r, ok := tt.Find("001"); ok {
			tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			time.Sleep(160 * time.Millisecond)
			tt.Frame()
			snapshot(t, tt, "frame-tabs-hover")
		}
		tt.Resize(900, 860)
		tt.Frame()
		tt.Frame()
		snapshot(t, tt, "frame-tabs-scroll")
	}
}

// TestNewTabMenu: the button adding a tab offers a folder and the recent
// repositories.
func TestNewTabMenu(t *testing.T) {
	_, tt := newTestFrame(t, testRepo(t))
	if err := tt.Click(locales.TabNewTip()); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if !slices.Contains(menu, locales.FileOpenFolder()) || !slices.Contains(menu, locales.FileOpenRecent()) {
		t.Fatalf("menu %q", menu)
	}
}

// TestSoloFrameHidesTabBar: a window opened on one project alone shows no
// tab bar.
func TestSoloFrameHidesTabBar(t *testing.T) {
	f, tt := newTestFrame(t, testRepo(t))
	f.setSolo(true)
	tt.Frame()
	if f.tabBarNeeded() {
		t.Fatal("a window opened alone shows its tab bar")
	}
	if err := tt.Click(locales.TabNewTip()); err == nil {
		t.Fatal("the tab bar of a window opened alone takes a click")
	}
	snapshot(t, tt, "frame-solo")
}

// TestProjectTabsScroll: tabs that do not fit scroll, and the one chosen
// comes into view.
func TestProjectTabsScroll(t *testing.T) {
	var dirs []string
	for range 6 {
		dirs = append(dirs, testRepo(t))
	}
	f, tt := newTestFrame(t, dirs...)
	tt.Resize(900, 860)
	tt.Frame()
	tt.Frame()
	if f.tabScroll.MaxX() <= 0 {
		t.Fatalf("the tabs do not scroll: maxX %v", f.tabScroll.MaxX())
	}
	if os.Getenv("GODIFF_SNAPSHOTS") != "" {
		snapshot(t, tt, "frame-tabs-scroll")
		name := filepath.Base(f.projects[0].repo.Root)
		if r, ok := tt.Find(name); ok {
			tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			tt.Frame()
			tt.Frame()
			snapshot(t, tt, "frame-tabs-scroll-hover")
		}
	}
	if _, ok := tt.Find(locales.TabScrollEnd()); !ok {
		t.Fatal("no button jumps the tabs to their end")
	}
	if err := tt.Click(locales.TabScrollEnd()); err != nil {
		t.Fatal(err)
	}
	// The Tester's clock stands still: advance it past the tabs' glide.
	tt.Advance(50 * time.Millisecond)
	if f.tabScroll.X() <= 0 {
		t.Fatalf("the button did not scroll the tabs: X %v", f.tabScroll.X())
	}
	// A tab chosen comes back into view.
	before := f.tabScroll.X()
	f.switchTab(0)
	for range 8 {
		tt.Frame()
	}
	if f.tabScroll.X() >= before {
		t.Errorf("the tab chosen did not come into view: X %v, before %v", f.tabScroll.X(), before)
	}
}

// TestProjectTabClose: the tabs close around the one the menu chose.
func TestProjectTabClose(t *testing.T) {
	a, b, c := testRepo(t), testRepo(t), testRepo(t)
	rootA, rootB, rootC := repoRoot(t, a), repoRoot(t, b), repoRoot(t, c)

	f, _ := newTestFrame(t, a, b, c)
	f.current = 1
	f.closeLeft(1)
	if len(f.projects) != 2 || f.current != 0 {
		t.Fatalf("after closing left: %d projects, current %d", len(f.projects), f.current)
	}
	if f.projects[0].repo.Root != rootB || f.projects[1].repo.Root != rootC {
		t.Fatalf("after closing left: %q", f.roots())
	}
	f.closeRight(0)
	if len(f.projects) != 1 || f.projects[0].repo.Root != rootB {
		t.Fatalf("after closing right: %q", f.roots())
	}

	f, _ = newTestFrame(t, a, b, c)
	f.closeOthers(2)
	if len(f.projects) != 1 || f.projects[0].repo.Root != rootC {
		t.Fatalf("after closing others: %q", f.roots())
	}

	f, _ = newTestFrame(t, a, b)
	if got := f.detach(1); got == nil || got.repo.Root != rootB {
		t.Fatalf("detached %v", got)
	}
	if len(f.projects) != 1 || f.projects[0].repo.Root != rootA {
		t.Fatalf("after detaching: %q", f.roots())
	}
}

// roots lists the repositories of the frame's tabs, in order.
func (f *frame) roots() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	roots := make([]string, len(f.projects))
	for i, p := range f.projects {
		roots[i] = p.repo.Root
	}
	return roots
}

func repoRoot(t *testing.T, dir string) string {
	t.Helper()
	repo, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return repo.Root
}
