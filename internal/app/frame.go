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
	"github.com/egoist/mygo/ui"
)

// frame is a native window holding the projects shown as tabs.
type frame struct {
	mu       sync.Mutex
	win      *mygo.Window
	projects []*window
	current  int
	// solo is set for a window opened on one project alone, which needs no
	// tab bar until another project joins it.
	solo bool
	// tabScroll keeps where the tabs are scrolled to.
	tabScroll ui.ScrollState
	// revealTab asks the next frame to scroll the tab shown into view.
	revealTab bool
	// scrollButtonShown is whether the jump button was drawn last frame,
	// which takes room from the tabs.
	scrollButtonShown bool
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
func newFrame() *frame {
	f := &frame{}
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

// focusTab makes p the tab of the frame shown.
func (f *frame) focusTab(p *window) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, q := range f.projects {
		if q == p {
			f.current = i
			f.revealTab = true
			return
		}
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
func (f *frame) view(c *ui.Context) {
	if p := f.currentProject(); p != nil {
		p.view(c)
	}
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
	defer f.mu.Unlock()
	return !f.solo || len(f.projects) > 1
}

// applySettings takes settings changed in the file or the menus.
func (f *frame) applySettings(s Settings) {
	f.mu.Lock()
	ps := append([]*window(nil), f.projects...)
	f.mu.Unlock()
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
	}
	f.current = i
	f.revealTab = true
	title := windowTitle(p.repo.Root, p.source)
	f.mu.Unlock()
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
	nf.solo = true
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
	overflow := f.tabScroll.MaxX > 0.5
	f.mu.Lock()
	if overflow != f.scrollButtonShown {
		f.scrollButtonShown = overflow
		if overflow {
			// The button takes room: show the tab chosen within what is
			// left.
			f.revealTab = true
		}
	}
	ps := append([]*window(nil), f.projects...)
	cur := f.current
	reveal := f.revealTab
	f.revealTab = false
	f.mu.Unlock()
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
		if overflow {
			f.tabScrollButton(c)
		}
		// The strip clips the scroll bar that a hovering pointer would show
		// below it: the tabs keep their height, the bar stays out of sight.
		ui.Row(c).Height(32).AlignItems(ui.Start).Clip().Shrink(1).MinWidth(0).Children(func() {
			ui.ScrollHorizontal(c).Height(56).AlignItems(ui.Start).Shrink(1).MinWidth(0).
				TrackScroll(&f.tabScroll).Children(func() {
				ui.Row(c).Height(32).Gap(6).AlignItems(ui.Center).Children(func() {
					for i, p := range ps {
						f.projectTab(c, i, p, i == cur, reveal && i == cur)
					}
				})
			})
		})
		f.newTabButton(c)
	})
}

// tabScrollButton jumps the tabs between their start and their end.
func (f *frame) tabScrollButton(c *ui.Context) {
	t := c.Theme()
	atEnd := f.tabScroll.X >= f.tabScroll.MaxX-0.5
	icon, tip := iconChevronRight, locales.TabScrollEnd()
	if atEnd {
		icon, tip = iconChevronLeft, locales.TabScrollStart()
	}
	b := ui.ButtonBase(c).Size(24, 24).Radius(6).Center().
		Label(tip).Tooltip(tip).FocusRing(false).Cursor(ui.CursorPointer).
		Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	if b.Pressed() {
		b.Background(colHoverSoft)
	} else if b.Hovered() {
		b.Background(colChip)
	}
	if b.Clicked() {
		x := float32(math.MaxFloat32)
		if atEnd {
			x = 0
		}
		f.tabScroll.ScrollTo(x, 0, ui.Animation{Duration: time.Millisecond, Ease: ui.EaseOut})
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(uiSize(13)).TextColor(t.TextMuted)
	})
}

// newTabButton draws the button that adds a project, whose menu opens a
// folder or one of the recent repositories.
func (f *frame) newTabButton(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(28, 28).Radius(7).Center().
		Label(locales.TabNewTip()).Tooltip(locales.TabNewTip()).TextColor(t.TextMuted).Cursor(ui.CursorPointer).
		Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	if b.Pressed() {
		b.Background(colHoverSoft)
	} else if b.Hovered() {
		b.Background(colChip)
	}
	b.Children(func() { ui.Icon(c, iconPlus).FontSize(uiSize(16)) })
	b.Menu(func(m *ui.Menu) {
		if m.Item(locales.FileOpenFolder()).Chosen() {
			openFolder()
		}
		recent := state.Recent()
		sub := m.Submenu(locales.FileOpenRecent(), func(m *ui.Menu) {
			if len(recent) == 0 {
				m.Item(locales.NoRecent()).Disabled(true)
				return
			}
			for _, root := range recent {
				if m.Item(abbreviateHome(root)).Chosen() {
					go openRecent(root)
				}
			}
			m.Separator()
			if m.Item(locales.RecentClearMenu()).Chosen() {
				state.ClearRecent()
				mygo.App.SetMenu(buildMenu())
			}
		})
		sub.Disabled(len(recent) == 0)
	})
}

// projectTab draws the tab of a project, its name and the branch it
// reviews, with the ways to close it.
func (f *frame) projectTab(c *ui.Context, i int, p *window, active, reveal bool) {
	t := c.Theme()
	root := p.repo.Root
	name := filepath.Base(root)
	// The tab shown keeps its name and branch as full as the window
	// allows; the others give way to it.
	maxWidth := float32(240)
	if active {
		maxWidth = 600
	}
	tab := ui.Row(c).Key(root).Height(32).Shrink(1).MinWidth(90).MaxWidth(maxWidth).
		Padding(0, 5).Gap(6).Radius(8).AlignItems(ui.Center).Label(root).Tooltip(root).
		Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	switch {
	case active:
		tab.Background(t.Accent.Alpha(0.18)).Border(1, t.Accent.Alpha(0.35))
	case tab.Pressed():
		tab.Background(t.Accent.Alpha(0.24))
	case tab.Hovered():
		tab.Background(t.Accent.Alpha(0.14))
	}
	tab.ContextMenu(func(m *ui.Menu) { f.tabMenu(c, m, i) })
	tab.Children(func() {
		label := ui.ButtonBase(c).Grow(1).MinWidth(0).Height(26).Padding(0, 8).Radius(7).
			Label(name).FocusRing(false).Cursor(ui.CursorPointer).
			Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
		if label.Clicked() {
			f.switchTab(i)
		}
		if !active && label.Pressed() {
			label.Background(colHoverSoft)
		}
		label.Children(func() {
			color := t.TextMuted
			if active || label.Hovered() {
				color = t.Text
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				title := ui.Text(c, name).FontSize(uiSize(13)).FontWeight(500).SingleLine().TextColor(color)
				if active {
					title.FontWeight(600)
				}
				if p.branch != "" {
					ui.Row(c).Gap(3).Shrink(1).MinWidth(0).Children(func() {
						ui.Icon(c, iconBranch).FontSize(uiSize(10)).TextColor(t.TextMuted)
						ui.Text(c, p.branch).FontSize(uiSize(11)).SingleLine().TextColor(t.TextMuted).
							Shrink(1).MinWidth(0)
					})
				}
			})
		})
		close := ui.ButtonBase(c).Size(18, 18).Radius(5).Center().
			Label(locales.TabCloseTip()).Tooltip(locales.TabCloseTip()).FocusRing(false).Cursor(ui.CursorPointer)
		switch {
		case close.Pressed():
			close.Background(colHoverSoft)
		case close.Hovered():
			close.Background(colChip)
		}
		if !active && !label.Hovered() && !close.Hovered() {
			// The close button stays out of the way of a tab that is not
			// the one shown, until the pointer comes near it.
			close.Opacity(0.45)
		}
		if close.Clicked() {
			f.closeProject(i)
		}
		close.Children(func() {
			ui.Icon(c, iconClose).FontSize(uiSize(10)).TextColor(t.TextMuted)
		})
	})
	if reveal {
		// The tab shown comes into view as it is chosen or added, and the
		// user scrolls the others away after.
		tab.ScrollIntoView()
	}
}

// tabMenu fills the menu of the tab at i.
func (f *frame) tabMenu(c *ui.Context, m *ui.Menu, i int) {
	f.mu.Lock()
	n := len(f.projects)
	root := ""
	if i >= 0 && i < n {
		root = f.projects[i].repo.Root
	}
	f.mu.Unlock()
	if m.Item(locales.TabClose()).Chosen() {
		f.closeProject(i)
	}
	if m.Item(locales.TabCloseOthers()).Disabled(n <= 1).Chosen() {
		f.closeOthers(i)
	}
	if m.Item(locales.TabCloseLeft()).Disabled(i <= 0).Chosen() {
		f.closeLeft(i)
	}
	if m.Item(locales.TabCloseRight()).Disabled(i >= n-1).Chosen() {
		f.closeRight(i)
	}
	m.Separator()
	if m.Item(locales.TabOpenAlone()).Chosen() {
		f.moveToNewFrame(i)
	}
	if m.Item(fileManagerLabel()).Disabled(root == "").Chosen() {
		revealInFileManager(root)
	}
	if m.Item(locales.TabCopyPath()).Chosen() {
		c.WriteClipboard(root)
	}
}
