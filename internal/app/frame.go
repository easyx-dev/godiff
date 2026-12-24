package app

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// frameTab is a tab of the frame, as it shows.
type frameTab struct {
	root   string
	name   string
	branch string
	active bool
}

// frame is a native window holding the projects shown as tabs.
type frame struct {
	mu       sync.Mutex
	win      *mygo.Window
	projects []*window
	current  int
	// solo is set for a window opened on one project alone, which needs no
	// tab bar until another project joins it.
	solo bool
	// revealTab asks the next tab built to scroll the tab shown into view.
	revealTab bool

	// The signals the views follow.
	projectsV []*window
	tabsV     *ui.Signal[[]frameTab]
	currentV  *ui.Signal[int]
	tabScroll *ui.ScrollState
	overflowV *ui.Signal[bool]
	focusedV  *ui.Signal[bool]
	soloV     *ui.Signal[bool]
	// tabEls are the tabs made, by root, to bring the one shown into
	// view when it is chosen again.
	tabEls map[string]ui.Element
}

var (
	framesMu sync.Mutex
	frames   []*frame
	// active is the frame with the focus, where a project opens.
	active *frame
	// openMu serializes opening repositories from outside the UI: the
	// command line and the system's open events may both name a file at
	// once, and it opens as one tab of one frame.
	openMu sync.Mutex
)

// newFrame makes a window for projects.
// init makes the signals of a frame.
func (f *frame) init() {
	f.tabsV = ui.NewSignalFunc([]frameTab(nil), nil)
	f.currentV = ui.NewSignal(-1)
	f.tabScroll = ui.NewScrollState()
	f.overflowV = ui.NewSignal(false)
	f.focusedV = ui.NewSignal(false)
	f.soloV = ui.NewSignal(false)
	f.tabEls = map[string]ui.Element{}
}

// setSolo opens or closes the tab bar of a window opened on one project
// alone.
func (f *frame) setSolo(solo bool) {
	f.mu.Lock()
	f.solo = solo
	f.mu.Unlock()
	f.soloV.Set(solo)
}

func newFrame() *frame {
	f := &frame{}
	f.init()
	framesMu.Lock()
	first := len(frames) == 0
	frames = append(frames, f)
	active = f
	framesMu.Unlock()

	opts := mygo.WindowOptions{
		Title:          "Godiff",
		Width:          1280,
		Height:         860,
		MinWidth:       720,
		MinHeight:      420,
		TitleBarStyle:  mygo.TitleBarHidden,
		TitleBarHeight: 52,
		// The traffic lights sit in the title bar along the top that the
		// view draws, centered on it. No toolbar gives them their room: in
		// full screen its empty band would come back with the menu bar and
		// cover the bar.
		TrafficLightPosition: &mygo.Point{X: 19, Y: 19},
		Vibrancy:             mygo.VibrancySidebar,
		Content:              ui.View(f.view),
	}
	// The first window keeps its place; a window opened later does not
	// share its size and position with the others.
	if first {
		opts.StateKey = "main"
	}
	f.win = mygo.NewWindow(opts)
	setWindowIcon(f.win)

	offSettings := cfg.OnChange(func(s Settings) { f.win.Update(func() { f.applySettings(s) }) })
	f.win.OnClosed(func() { f.closed(offSettings) })
	f.win.OnFocus(func() { f.focused() })
	return f
}

// targetFrame returns the frame with the focus, or a new one, where a
// project opens.
func targetFrame() *frame {
	framesMu.Lock()
	f := active
	framesMu.Unlock()
	if f == nil || f.win == nil || f.win.IsDestroyed() {
		return newFrame()
	}
	return f
}

// openProject opens the repository holding dir as a tab of the frame with
// the focus, or of a new frame.
func openProject(dir string, src source) error {
	openMu.Lock()
	defer openMu.Unlock()
	return openProjectTo(targetFrame(), dir, src)
}

// openFileProject opens the repository holding the file at path, with the
// file shown in the Files tab.
func openFileProject(path string) error {
	openMu.Lock()
	defer openMu.Unlock()
	return openFileTo(targetFrame(), path)
}

// openFileTo opens the repository holding the file at path as a tab of f,
// with the file shown in the Files tab.
func openFileTo(f *frame, path string) error {
	repo, err := git.Open(path)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	// The path of the repository is the one git names, with the links of
	// the filesystem resolved.
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	root := repo.Root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("godiff: %q is not a file of the repository", path)
	}
	p := f.open(repo, source{kind: sourceWorkingTree})
	rel = filepath.ToSlash(rel)
	show := func() { p.showFile(rel) }
	if f.win == nil {
		show()
	} else {
		f.win.Update(show)
	}
	return nil
}

// openProjectTo opens the repository holding dir as a tab of f.
func openProjectTo(f *frame, dir string, src source) error {
	repo, err := git.Open(dir)
	if err != nil {
		return err
	}
	if src.kind == sourceCommit {
		hash, err := repo.Resolve(src.ref)
		if err != nil {
			return err
		}
		src.ref = hash
	}
	f.open(repo, src)
	return nil
}

// open adds a repository to the frame, or brings the tab of one already
// open to the front, and returns its project.
func (f *frame) open(repo *git.Repo, src source) *window {
	f.mu.Lock()
	for _, p := range f.projects {
		if p.repo.Root == repo.Root {
			f.mu.Unlock()
			f.show()
			bring := func() {
				if p.source != src {
					p.setSource(src)
				}
				if i := f.indexOf(p); i >= 0 {
					f.switchTab(i)
				}
			}
			if f.win == nil {
				bring()
			} else {
				f.win.Update(bring)
			}
			return p
		}
	}
	p := newWindow(repo, src)
	p.frame = f
	p.win = f.win
	p.stop = make(chan struct{})
	// The project joins the frame before it loads, so that an open of the
	// same repository that comes meanwhile finds it.
	f.projects = append(f.projects, p)
	f.mu.Unlock()

	go noteRecent(repo.Root)
	// The tab, the loads that change what its view shows, and the saved
	// workspace run on the main thread: the frame may already be drawing
	// its other projects.
	addTab := func() {
		f.focusTab(p)
		if f.win != nil {
			f.win.SetTitle(windowTitle(p.repo.Root, p.source))
			f.win.Invalidate()
		}
		p.load()
		p.loadHistory()
		p.loadFiles()
		f.saveWorkspace()
	}
	if f.win == nil {
		addTab()
	} else {
		f.win.Update(addTab)
	}
	go p.watch(p.stop)
	p.captureIfAsked()
	f.show()
	return p
}

// publishTabs gives the tabs of the frame to the view: the main thread's
// only.
func (f *frame) publishTabs() {
	f.mu.Lock()
	tabs := make([]frameTab, 0, len(f.projects))
	projects := append([]*window(nil), f.projects...)
	cur := f.current
	for i, p := range f.projects {
		tabs = append(tabs, frameTab{root: p.repo.Root, name: filepath.Base(p.repo.Root), branch: p.branch, active: i == cur})
	}
	f.mu.Unlock()
	if f.tabsV == nil {
		return
	}
	f.tabsV.Set(tabs)
	f.currentV.Set(cur)
	f.revealChosenTab()
	_ = projects
}

// revealChosenTab brings the tab shown into view, once the frame shows it.
func (f *frame) revealChosenTab() {
	if !f.revealTab || f.currentV == nil {
		return
	}
	cur := f.currentV.Peek()
	f.mu.Lock()
	var root string
	if cur >= 0 && cur < len(f.projects) {
		root = f.projects[cur].repo.Root
	}
	f.mu.Unlock()
	el, ok := f.tabEls[root]
	if !ok {
		return // made with the next frame, which brings it into view
	}
	f.revealTab = false
	el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
}

// indexOf returns where the frame shows p, -1 when it does not.
func (f *frame) indexOf(p *window) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, q := range f.projects {
		if q == p {
			return i
		}
	}
	return -1
}

// indexOfRoot returns where the frame shows the project of a root, -1 when
// it does not.
func (f *frame) indexOfRoot(root string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, q := range f.projects {
		if q.repo.Root == root {
			return i
		}
	}
	return -1
}

// focusTab makes p the tab of the frame shown.
func (f *frame) focusTab(p *window) {
	f.mu.Lock()
	found := false
	for i, q := range f.projects {
		if q == p {
			f.current = i
			f.revealTab = true
			found = true
			break
		}
	}
	f.mu.Unlock()
	if found {
		f.publishTabs()
	}
}

// show brings the frame to the front.
func (f *frame) show() {
	if f.win == nil {
		return
	}
	f.win.Show()
	f.win.Focus()
	framesMu.Lock()
	active = f
	framesMu.Unlock()
}

// view draws the project shown, the tab bar above it.
func (f *frame) view() {
	ui.DynamicOn(func() *window {
		cur := f.currentV.Get()
		ps := f.projectsSnapshot()
		if cur < 0 || cur >= len(ps) {
			return nil
		}
		return ps[cur]
	}, func(p *window) {
		if p != nil {
			p.view()
		}
	})
}

// projectsSnapshot returns the projects of the frame.
func (f *frame) projectsSnapshot() []*window {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*window(nil), f.projects...)
}

// currentProject returns the project shown, nil for an empty frame.
func (f *frame) currentProject() *window {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.currentProjectLocked()
}

func (f *frame) currentProjectLocked() *window {
	if f.current < 0 || f.current >= len(f.projects) {
		return nil
	}
	return f.projects[f.current]
}

// tabBarNeeded reports whether the frame shows its tab bar: a project
// opened alone needs none, until another project joins it.
func (f *frame) tabBarNeeded() bool {
	f.mu.Lock()
	ok := !f.solo || len(f.projects) > 1
	f.mu.Unlock()
	return ok
}

// applySettings takes settings changed in the file or the menus.
func (f *frame) applySettings(s Settings) {
	ps := f.projectsSnapshot()
	for _, p := range ps {
		p.applySettings(s)
	}
}

// focused keeps the frame as the one where projects open.
func (f *frame) focused() {
	framesMu.Lock()
	active = f
	framesMu.Unlock()
	if p := f.currentProject(); p != nil {
		go p.checkChanges(nil)
	}
	saveWorkspace()
}

// closed ends the frame's projects and forgets it.
func (f *frame) closed(offSettings func()) {
	offSettings()
	f.mu.Lock()
	ps := f.projects
	f.projects = nil
	f.mu.Unlock()
	closeProjects(ps)
	framesMu.Lock()
	for i, o := range frames {
		if o == f {
			frames = append(frames[:i], frames[i+1:]...)
			break
		}
	}
	if active == f {
		active = nil
		if len(frames) > 0 {
			active = frames[len(frames)-1]
		}
	}
	framesMu.Unlock()
	f.publishTabs()
	saveWorkspace()
}

// switchTab shows the project at i, keeping the sidebar as it was.
func (f *frame) switchTab(i int) {
	f.mu.Lock()
	if i < 0 || i >= len(f.projects) {
		f.mu.Unlock()
		return
	}
	p := f.projects[i]
	if old := f.currentProjectLocked(); old != nil && old != p {
		p.sidebarShown, p.sidebarWidth = old.sidebarShown, old.sidebarWidth
		p.dragWidth = p.sidebarWidth
		p.sidebarShownV.Set(p.sidebarShown)
		p.sidebarWidthV.Set(p.sidebarWidth)
	}
	f.current = i
	f.revealTab = true
	title := windowTitle(p.repo.Root, p.source)
	f.mu.Unlock()
	f.publishTabs()
	if f.win != nil {
		f.win.SetTitle(title)
		f.win.Invalidate()
	}
	f.saveWorkspace()
}

// cycleTab shows the tab delta places after the one shown.
func (f *frame) cycleTab(delta int) {
	f.mu.Lock()
	n := len(f.projects)
	cur := f.current
	f.mu.Unlock()
	if n == 0 {
		return
	}
	f.switchTab(((cur+delta)%n + n) % n)
}

// closeCurrent closes the tab shown.
func (f *frame) closeCurrent() {
	f.mu.Lock()
	i := f.current
	f.mu.Unlock()
	f.closeProject(i)
}

// closeProject closes the tab at i.
func (f *frame) closeProject(i int) {
	p := f.detach(i)
	if p == nil {
		return
	}
	stopProject(p)
	f.afterClose()
}

// closeOthers closes every tab but the one at i.
func (f *frame) closeOthers(i int) {
	f.mu.Lock()
	if i < 0 || i >= len(f.projects) {
		f.mu.Unlock()
		return
	}
	keep := f.projects[i]
	closed := append(append([]*window(nil), f.projects[:i]...), f.projects[i+1:]...)
	f.projects = []*window{keep}
	f.current = 0
	f.mu.Unlock()
	closeProjects(closed)
	f.afterClose()
}

// closeLeft closes the tabs before i.
func (f *frame) closeLeft(i int) {
	f.mu.Lock()
	if i <= 0 || i >= len(f.projects) {
		f.mu.Unlock()
		return
	}
	closed := append([]*window(nil), f.projects[:i]...)
	f.projects = append([]*window(nil), f.projects[i:]...)
	f.current = max(f.current-i, 0)
	f.mu.Unlock()
	closeProjects(closed)
	f.afterClose()
}

// closeRight closes the tabs after i.
func (f *frame) closeRight(i int) {
	f.mu.Lock()
	if i < 0 || i >= len(f.projects)-1 {
		f.mu.Unlock()
		return
	}
	closed := append([]*window(nil), f.projects[i+1:]...)
	f.projects = append([]*window(nil), f.projects[:i+1]...)
	if f.current > i {
		f.current = i
	}
	f.mu.Unlock()
	closeProjects(closed)
	f.afterClose()
}

// moveToNewFrame takes the tab at i out of the frame and shows it in a
// window of its own.
func (f *frame) moveToNewFrame(i int) {
	f.mu.Lock()
	if i < 0 || i >= len(f.projects) {
		f.mu.Unlock()
		return
	}
	p := f.projects[i]
	root, src := p.repo.Root, p.source
	f.mu.Unlock()
	nf := newFrame()
	nf.setSolo(true)
	if err := openProjectTo(nf, root, src); err != nil {
		nf.win.Close()
		return
	}
	f.closeProject(i)
}

// detach takes the tab at i out of the frame and returns its project.
func (f *frame) detach(i int) *window {
	f.mu.Lock()
	defer f.mu.Unlock()
	if i < 0 || i >= len(f.projects) {
		return nil
	}
	p := f.projects[i]
	f.projects = append(f.projects[:i], f.projects[i+1:]...)
	switch {
	case f.current > i:
		f.current--
	case f.current == i:
		f.current = min(i, len(f.projects)-1)
		if f.current < 0 {
			f.current = 0
		}
	}
	return p
}

// afterClose shows the project left, or closes the empty frame.
func (f *frame) afterClose() {
	f.mu.Lock()
	n := len(f.projects)
	var title string
	if p := f.currentProjectLocked(); p != nil {
		title = windowTitle(p.repo.Root, p.source)
		f.revealTab = true
	}
	f.mu.Unlock()
	f.publishTabs()
	saveWorkspace()
	if n == 0 {
		if f.win != nil {
			f.win.Close()
		}
		return
	}
	if f.win != nil {
		f.win.SetTitle(title)
		f.win.Invalidate()
	}
}

func stopProject(p *window) {
	if p.stop != nil {
		close(p.stop)
		p.stop = nil
	}
	// The viewer's video decodes on a goroutine of its own, which stops
	// with its player.
	if p.browse.video != nil {
		p.browse.video.Close()
		p.browse.video = nil
	}
}

func closeProjects(ps []*window) {
	for _, p := range ps {
		stopProject(p)
	}
}

// saveWorkspace remembers the tabs of the frame with the other frames'.
func (f *frame) saveWorkspace() { saveWorkspace() }

// saveWorkspace remembers the projects of every frame, and the one shown.
func saveWorkspace() {
	framesMu.Lock()
	fs := append([]*frame(nil), frames...)
	act := active
	framesMu.Unlock()
	tabs := make([][]string, 0, len(fs))
	currents := make([]int, 0, len(fs))
	ai := 0
	for i, f := range fs {
		f.mu.Lock()
		roots := make([]string, len(f.projects))
		for j, p := range f.projects {
			roots[j] = p.repo.Root
		}
		cur := f.current
		f.mu.Unlock()
		tabs = append(tabs, roots)
		currents = append(currents, cur)
		if f == act {
			ai = i
		}
	}
	state.SetWorkspace(tabs, currents, ai)
}

// tabs draws the projects' tabs, which scroll when they do not fit, and
// the button adding one.
func (f *frame) tabs(c *ui.Context) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(func() {
		ui.Show(f.overflowV.Get, func() { f.tabScrollButton(c) })
		// The strip clips the scroll bar that a hovering pointer would show
		// below it: the tabs keep their height, the bar stays out of sight.
		ui.Row().Style(s.Height(32), s.Align(s.Start), s.Overflow(s.Clip), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.ScrollView().Style(s.Height(56), s.Align(s.Start), s.Direction(s.Horizontal), s.Overflow(s.ScrollX),
				s.Shrink(1), s.MinWidth(0)).TrackScroll(f.tabScroll).Children(func() {
				ui.Row().Style(s.Height(32), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.For(f.tabsV, func(t frameTab) string { return t.root }, func(t frameTab) {
						f.projectTab(c, t)
					})
				})
			})
		})
		f.newTabButton(c)
	})
	ui.Watch(f.tabScroll.MaxX, func(m, prev float32) {
		if over := m > 0.5; over != f.overflowV.Peek() {
			f.overflowV.Set(over)
		}
	})
}

// tabScrollButton jumps the tabs between their start and their end.
func (f *frame) tabScrollButton(c *ui.Context) {
	atEnd := func() bool { return f.tabScroll.X() >= f.tabScroll.MaxX()-0.5 }
	b := ui.ButtonBase().Style(s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(colChip)), s.Pressed(s.Background(colHoverSoft))).Label(func() string {
		if atEnd() {
			return locales.TabScrollStart()
		}
		return locales.TabScrollEnd()
	}).FocusRing(false)
	b.Tooltip(func() string {
		if atEnd() {
			return locales.TabScrollStart()
		}
		return locales.TabScrollEnd()
	})
	b.OnClick(func() {
		x := float32(math.MaxFloat32)
		if atEnd() {
			x = 0
		}
		f.tabScroll.ScrollTo(x, 0, ui.Animation{Duration: time.Millisecond, Ease: ui.EaseOut})
	})
	b.Children(func() {
		ui.DynamicOn(atEnd, func(end bool) {
			ic := iconChevronRight
			if end {
				ic = iconChevronLeft
			}
			ui.Icon(ic).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// newTabButton draws the button that adds a project, whose menu opens a
// folder or one of the recent repositories.
func (f *frame) newTabButton(c *ui.Context) {
	b := ui.ButtonBase().Style(s.Width(28), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.Background(colChip)), s.Pressed(s.Background(colHoverSoft))).Label(locales.TabNewTip())
	b.Tooltip(locales.TabNewTip())
	b.Children(func() { ui.Icon(iconPlus).Style(s.FontSize(uiSize(16))) })
	b.Menu(func(m *ui.Menu) {
		m.Item(locales.FileOpenFolder()).OnClick(openFolder)
		recent := state.Recent()
		sub := m.Submenu(locales.FileOpenRecent(), func(m *ui.Menu) {
			if len(recent) == 0 {
				m.Item(locales.NoRecent()).Disabled(true)
				return
			}
			for _, root := range recent {
				root := root
				m.Item(abbreviateHome(root)).OnClick(func() { go openRecent(root) })
			}
			m.Separator()
			m.Item(locales.RecentClearMenu()).OnClick(func() {
				state.ClearRecent()
				mygo.App.SetMenu(buildMenu())
			})
		})
		sub.Disabled(len(recent) == 0)
	})
}

// projectTab draws the tab of a project, its name and the branch it
// reviews, with the ways to close it.
func (f *frame) projectTab(c *ui.Context, t frameTab) {
	// The tab shown keeps its name and branch as full as the window
	// allows; the others give way to it.
	maxWidth := float32(240)
	if t.active {
		maxWidth = 600
	}
	tab := ui.Row().Style(s.Height(32), s.Shrink(1), s.MinWidth(90), s.MaxWidth(maxWidth), s.Padding(0, 5), s.Gap(6), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Accent.Alpha(0.14))), s.Pressed(s.Background(s.Palette.Accent.Alpha(0.24)))).Label(t.root)
	if t.active {
		tab.Style(s.Background(s.Palette.Accent.Alpha(0.18)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.35)))
	}
	tab.Tooltip(t.root)
	tab.ContextMenu(func(m *ui.Menu) { f.tabMenu(c, m, t.root) })
	f.tabEls[t.root] = tab
	tab.Children(func() {
		label := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Height(26), s.Padding(0, 8), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(colHoverSoft))).Label(t.name).FocusRing(false)
		label.OnClick(func() {
			if i := f.indexOfRoot(t.root); i >= 0 {
				f.switchTab(i)
			}
		})
		label.Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(func() {
				title := ui.Text(t.name).Style(s.FontSize(uiSize(13)), s.FontWeight(s.Medium), s.SingleLine(true))
				if t.active {
					title.Style(s.FontWeight(s.Semibold))
				}
				if t.branch != "" {
					ui.Row().Style(s.Gap(3), s.Shrink(1), s.MinWidth(0)).Children(func() {
						ui.Icon(iconBranch).Style(s.FontSize(uiSize(10)), s.TextColor(s.Palette.TextMuted))
						ui.Text(t.branch).Style(s.FontSize(uiSize(11)), s.SingleLine(true), s.TextColor(s.Palette.TextMuted),
							s.Shrink(1), s.MinWidth(0))
					})
				}
			})
		})
		closeBtn := ui.ButtonBase().Style(s.Width(18), s.Height(18), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(colChip)), s.Pressed(s.Background(colHoverSoft))).Label(locales.TabCloseTip()).FocusRing(false)
		closeBtn.Tooltip(locales.TabCloseTip())
		if !t.active {
			// The close button stays out of the way of a tab that is not
			// the one shown, until the pointer comes near it.
			closeBtn.Style(s.Opacity(0.45), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
		}
		closeBtn.OnClick(func() {
			if i := f.indexOfRoot(t.root); i >= 0 {
				f.closeProject(i)
			}
		})
		closeBtn.Children(func() {
			ui.Icon(iconClose).Style(s.FontSize(uiSize(10)), s.TextColor(s.Palette.TextMuted))
		})
	})
	// The tab shown comes into view as it is chosen or added, and the user
	// scrolls the others away after.
	if t.active && f.revealTab {
		f.revealTab = false
		tab.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
	}
}

// tabMenu fills the menu of the tab of a root.
func (f *frame) tabMenu(c *ui.Context, m *ui.Menu, root string) {
	f.mu.Lock()
	n := len(f.projects)
	f.mu.Unlock()
	i := f.indexOfRoot(root)
	m.Item(locales.TabClose()).OnClick(func() { f.closeProject(i) })
	m.Item(locales.TabCloseOthers()).Disabled(n <= 1).OnClick(func() { f.closeOthers(i) })
	m.Item(locales.TabCloseLeft()).Disabled(i <= 0).OnClick(func() { f.closeLeft(i) })
	m.Item(locales.TabCloseRight()).Disabled(i >= n-1).OnClick(func() { f.closeRight(i) })
	m.Separator()
	m.Item(locales.TabOpenAlone()).OnClick(func() { f.moveToNewFrame(i) })
	m.Item(fileManagerLabel()).Disabled(root == "").OnClick(func() { revealInFileManager(root) })
	m.Item(locales.TabCopyPath()).OnClick(func() { c.WriteClipboard(root) })
}
