package app

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/fileicon"
	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// treeNode is a row of the file tree: a file, or a directory with the
// chain of directories holding only it compacted into one row, as
// src/app/components.
type treeNode struct {
	name     string
	dir      bool
	file     int    // the file's index in window.files
	path     string // a directory's
	group    int    // a group's index, -1 for the others
	children []string
}

// The sidebar's width: its default, its bounds, and the width below which
// dragging hides it.
const (
	sidebarDefault  = 292
	sidebarMin      = 220
	sidebarMax      = 640
	sidebarCollapse = 80
)

// fuzzyMatch reports whether the runes of query appear in s in order.
func fuzzyMatch(s, query string) bool {
	if query == "" {
		return true
	}
	s, query = strings.ToLower(s), strings.ToLower(query)
	i := 0
	for _, r := range s {
		if i < len(query) && r == rune(query[i]) {
			i++
		}
	}
	return i >= len(query)
}

// fileVisible reports whether a file shows: it passes the filter and,
// while finding, holds a match.
func (w *window) fileVisible(i int) bool {
	f := w.files[i]
	if !w.hasContent(f) {
		return false
	}
	if !fuzzyMatch(f.Path, strings.TrimSpace(w.filter)) {
		return false
	}
	if w.finding && strings.TrimSpace(w.query) != "" {
		return w.fileMatches[i]
	}
	return true
}

// hasContent reports whether a file has something to show: files whose
// only changes were whitespace, hidden, have nothing.
func (w *window) hasContent(f *fileState) bool {
	return len(f.Hunks) > 0 || f.Binary || f.Directory || f.Submodule || f.TooLarge || f.Note != "" ||
		f.Status != diff.Modified || f.OldPath != f.Path || f.ModeChange != ""
}

// fileNote returns why a file's lines do not show, "" when they do.
func (w *window) fileNote(f *fileState) string {
	switch {
	case f.Submodule:
		return submoduleNote(f.File)
	case f.Note != "":
		return f.Note
	case f.Untracked > 0:
		return locales.NoteUntrackedMore(f.Untracked)
	case f.UntrackedDir:
		return locales.NoteUntrackedDir()
	case f.Binary:
		return locales.NoteBinary()
	case f.TooLarge:
		return locales.NoteTooLarge()
	case len(f.Hunks) == 0 && f.OldPath != f.Path:
		return locales.NoteRename()
	case len(f.Hunks) == 0 && f.ModeChange != "":
		return locales.NoteMode(f.ModeChange)
	case len(f.Hunks) == 0 && f.Status == diff.Added, len(f.Hunks) == 0 && f.Status == diff.Untracked:
		return locales.NoteEmptyAdded()
	case len(f.Hunks) == 0 && f.Status == diff.Deleted:
		return locales.NoteEmptyDeleted()
	case len(f.Hunks) == 0:
		return locales.NoteNoChanges()
	}
	return ""
}

// submoduleNote says what git told of a submodule, in the app's language:
// a submodule's changes are the files under it, which follow its entry.
func submoduleNote(f *diff.File) string {
	switch {
	case f.SubNote == "submodule deleted", zeroHash(f.SubNew):
		return locales.NoteSubmoduleDeleted()
	case f.SubNote == "new submodule", zeroHash(f.SubOld):
		return locales.NoteSubmoduleNew(shortHash(f.SubNew))
	case strings.Contains(f.SubNote, "not present"):
		return locales.NoteSubmoduleMissing(shortHash(f.SubOld), shortHash(f.SubNew))
	case f.SubDirty:
		return locales.NoteSubmoduleModified()
	case f.SubOld != "" && f.SubNew != "":
		return locales.NoteSubmoduleChanged(shortHash(f.SubOld), shortHash(f.SubNew))
	}
	return locales.NoteSubmoduleModified()
}

// buildTree lays out the tree of the files that show: under their groups,
// when the files are grouped, and under their submodule, when they are the
// changes of its own.
func (w *window) buildTree() {
	type dirNode struct {
		dirs  map[string]*dirNode
		order []string // names of dirs and files, in the files' order
		files map[string]int
	}
	newDir := func() *dirNode { return &dirNode{dirs: map[string]*dirNode{}, files: map[string]int{}} }
	items := map[string]*treeNode{}
	// The submodules that changed, by path: their row is the directory
	// holding the changes of their own.
	submodules := map[string]int{}
	for i, f := range w.files {
		if f.Submodule {
			submodules[f.Path] = i
		}
	}
	// tree builds the directories of some files, their keys made unique
	// by prefix.
	tree := func(files []int, prefix string) []string {
		root := newDir()
		for _, i := range files {
			f := w.files[i]
			parts := strings.Split(f.Path, "/")
			d := root
			for _, p := range parts[:len(parts)-1] {
				next := d.dirs[p]
				if next == nil {
					next = newDir()
					d.dirs[p] = next
					d.order = append(d.order, "d"+p)
				}
				d = next
			}
			name := parts[len(parts)-1]
			if f.Submodule {
				// The submodule's own row, over the changes of its own.
				if d.dirs[name] == nil {
					d.dirs[name] = newDir()
					d.order = append(d.order, "d"+name)
				}
				continue
			}
			d.files[name] = i
			d.order = append(d.order, "f"+name)
		}
		var walk func(d *dirNode, path string) []string
		walk = func(d *dirNode, path string) []string {
			var keys []string
			for _, o := range d.order {
				name := o[1:]
				if o[0] == 'f' {
					i := d.files[name]
					key := "f:" + w.files[i].Path
					items[key] = &treeNode{name: w.files[i].Name(), file: i, group: -1}
					keys = append(keys, key)
					continue
				}
				sub := d.dirs[name]
				label := name
				dir := path + name
				if i, ok := submodules[dir]; ok {
					// A submodule: its row stands for its gitlink, and the
					// changes of its own nest under it.
					key := "f:" + dir
					items[key] = &treeNode{name: w.files[i].Name(), dir: true, file: i, path: dir, group: -1,
						children: walk(sub, dir+"/")}
					keys = append(keys, key)
					continue
				}
				// Directories holding one directory alone join it.
				for len(sub.order) == 1 && sub.order[0][0] == 'd' {
					child := sub.order[0][1:]
					label += "/" + child
					dir += "/" + child
					sub = sub.dirs[child]
				}
				key := "d:" + prefix + dir
				items[key] = &treeNode{name: label, dir: true, file: -1, path: dir, group: -1, children: walk(sub, dir+"/")}
				keys = append(keys, key)
			}
			return keys
		}
		return walk(root, "")
	}
	byGroup := make([][]int, len(w.groups))
	var ungrouped []int
	for i, f := range w.files {
		if !w.fileVisible(i) {
			continue
		}
		if f.group >= 0 && f.group < len(w.groups) {
			byGroup[f.group] = append(byGroup[f.group], i)
		} else {
			ungrouped = append(ungrouped, i)
		}
	}
	var roots []string
	for gi, files := range byGroup {
		if len(files) == 0 {
			continue
		}
		g := w.groups[gi]
		key := "g:" + g.key
		items[key] = &treeNode{name: g.label, dir: true, file: -1, group: gi, children: tree(files, g.key+":")}
		roots = append(roots, key)
	}
	roots = append(roots, tree(ungrouped, "")...)
	w.treeRoots = roots
	w.treeItems = items
}

func statusLetter(f *fileState) string {
	switch f.Status {
	case diff.Untracked:
		return "U"
	case diff.Conflict:
		return "!"
	}
	return string(f.Status)
}

// compact writes a count briefly: 999, 1.2k, 15k, 1.2m.
func compact(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 10000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000), ".0") + "k"
	case n < 1000000:
		return fmt.Sprintf("%dk", (n+500)/1000)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000000), ".0") + "m"
}

// thousands writes a count with separators: 1,234.
func thousands(n int) string {
	st := fmt.Sprint(n)
	for i := len(st) - 3; i > 0; i -= 3 {
		st = st[:i] + "," + st[i:]
	}
	return st
}

// countable reports whether a file's lines were counted.
func countable(f *fileState) bool {
	return !f.Binary && !f.Directory && !f.TooLarge
}

// sidebarBg is the sidebar's background: none on macOS, where the
// window's material shows through, else the theme's surface.
func (w *window) sidebarBg() s.Color {
	if runtime.GOOS == "darwin" && w.win != nil {
		return s.Transparent
	}
	return pal.sidebarBg
}

// titleBarHeight is the height of the bars along the top, which centers
// their controls on the traffic lights: the room the controls take, at
// least 40, and in full screen only that, where they hide behind the menu
// bar.
func titleBarHeight() func() float32 {
	return func() float32 { return max(ui.Current().TitleBar().Get().Height, 40) }
}

// visibleTree lists the rows of the changes' tree, inside the directories
// open, as the rows draw them.
func (w *window) visibleTree() []treeRow {
	var rows []treeRow
	var walk func(keys []string, depth int)
	walk = func(keys []string, depth int) {
		for _, k := range keys {
			n := w.treeItems[k]
			if n == nil {
				continue
			}
			r := treeRow{key: k, depth: depth, label: n.name}
			open := !w.closedDirs[k]
			r.kind = treeRowDir
			r.name = n.name
			r.branch = len(n.children) > 0
			r.open = open
			r.muted = n.dir && false
			if n.file >= 0 {
				// A file's row, or a submodule's gitlink.
				f := w.files[n.file]
				sel := w.treeSelV.Peek() == k
				focused := w.treeList != nil && w.treeList.FocusWithin()
				fr := w.treeFileRow(f, n.name, n.name, sel, focused, false)
				fr.key, fr.depth = k, depth
				if n.dir {
					// A submodule: its row is a directory, and stands for a
					// change of its own.
					fr.kind = treeRowDir
					fr.branch = len(n.children) > 0
					fr.open = open
					fr.tag = true
					fr.adds, fr.dels, fr.counts = 0, 0, false
				}
				r = fr
			} else if n.group >= 0 && n.group < len(w.groups) {
				r.kind = treeRowGroup
				r.icon = iconLayers
			} else {
				r.icon = iconFolder
			}
			r.label = n.name
			rows = append(rows, r)
			if n.dir && open {
				walk(n.children, depth+1)
			}
		}
	}
	walk(w.treeRoots, 0)
	return rows
}

// treeCount counts the files under a row of the tree.
func (w *window) treeCount(key string) int {
	n := w.treeItems[key]
	if n == nil {
		return 0
	}
	if !n.dir {
		return 1
	}
	total := 0
	for _, k := range n.children {
		total += w.treeCount(k)
	}
	return total
}

// selectTreeFile chooses a file's row in the tree, as the surface
// scrolls to it.
func (w *window) selectTreeFile(i int) {
	if i < 0 || i >= len(w.files) {
		return
	}
	key := "f:" + w.files[i].Path
	if w.treeSel == key {
		return
	}
	w.treeSel = key
	w.treeSelV.Set(key)
	// The directories holding it open, and its group.
	changed := false
	for k, n := range w.treeItems {
		if !n.dir || !w.closedDirs[k] {
			continue
		}
		if (n.group >= 0 && n.group == w.files[i].group) || (n.path != "" && strings.HasPrefix(w.files[i].Path, n.path+"/")) {
			w.closedDirs[k] = false
			changed = true
		}
	}
	if changed {
		w.publishTree()
	}
	for r, row := range w.visibleTree() {
		if row.key == key {
			if w.treeList != nil {
				w.treeList.ScrollTo(r, s.Start)
			}
			return
		}
	}
}

// historyEntry is a row of the History tab: the uncommitted changes, or a
// commit. It is a value the list compares, so that a changed row is made
// again.
type historyEntry struct {
	key     string
	local   bool
	chosen  bool
	short   string
	subject string
	author  string
	when    string // how long ago
	full    string // the time it was made, for the tooltip
	label   string
}

func lowerTrim(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

// historyMatches reports whether a commit matches the history filter.
func historyMatches(cm *git.Commit, q string) bool {
	return strings.Contains(strings.ToLower(cm.Subject), q) || strings.HasPrefix(cm.Hash, q) || strings.Contains(strings.ToLower(cm.Author), q)
}

// sidebar draws the sidebar: its tabs, the filter, the list of the tab
// and the footer.
func (w *window) sidebar(c *ui.Context) {
	ui.Column().Style(s.Width(func() float32 { return w.sidebarWidthV.Get() }), s.NoShrink(true), s.Background(func() s.Color { return w.sidebarBg() })).Children(func() {
		// The views of the sidebar and its toggle: to the right on macOS,
		// under the traffic lights' side, and to the left elsewhere.
		mac := runtime.GOOS == "darwin"
		leftPad := func() float32 {
			bar := c.TitleBar().Get()
			if w.settings.SidebarPosition == "right" {
				return 10
			}
			return max(bar.Left+6, 10)
		}
		rightPad := func() float32 {
			bar := c.TitleBar().Get()
			if w.settings.SidebarPosition == "right" {
				return max(bar.Right+6, 10)
			}
			return 10
		}
		ui.Row().Style(s.Height(titleBarHeight()), s.Padding(func() s.Edges { return s.Pad(0, rightPad(), 0, leftPad()) }), s.Gap(6)).DragWindow().Children(func() {
			if mac {
				ui.Spacer()
			}
			w.tabControl()
			w.sidebarToggle()
			if !mac {
				ui.Spacer()
			}
		})
		ui.Column().Style(s.Padding(2, 10, 8)).Children(func() {
			ui.DynamicOn(w.tabV.Get, func(tab int) {
				switch tab {
				case 0:
					searchInput(w.filterV, locales.FilterFiles(), w.filterFocusV, func() {
						w.filter = w.filterV.Peek()
						w.matchesFor = "\x00"
						w.buildTree()
						w.updateMatches()
						w.publishTree()
						w.publishRows()
					})
				case 1:
					searchInput(w.filterHistoryV, locales.FilterHistory(), nil, func() {
						w.historyFilter = w.filterHistoryV.Peek()
						w.publishHistory()
					})
				case 2:
					searchInput(w.browse.filterV, locales.FilterFiles(), w.browse.filterFocusV, func() {
						w.browse.filter = w.browse.filterV.Peek()
						w.filterFiles()
						w.publishBrowse()
					})
				}
			})
		})
		ui.DynamicOn(w.tabV.Get, func(tab int) {
			switch tab {
			case 0:
				w.fileTree()
			case 1:
				w.historyView(c)
			default:
				w.filesSidebar()
			}
		})
		w.sidebarFooter(c)
	})
}

// tabControl switches the sidebar between the changes, the history and
// the files of the work tree.
func (w *window) tabControl() {
	type item struct {
		icon *ui.SVG
		name string
	}
	items := []item{{iconTree, locales.ChangesTab()}, {iconHistory, locales.HistoryTab()}, {iconFolder, locales.FilesTab()}}
	seg := ui.SegmentedBase(w.tabV)
	seg.Group.Style(s.Padding(2), s.Gap(2), s.Radius(8), s.Background(colTrackStrong)).Label(locales.SettingsSidebar()).Children(func() {
		for _, it := range items {
			seg.Segment().Style(s.Width(30), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Checked(s.Background(s.Palette.Surface), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadowSoft}), s.TextColor(s.Palette.Text)), s.Hover(s.Background(colChip))).Label(it.name).Tooltip(it.name).Children(func() {
				ui.Icon(it.icon).Style(s.FontSize(uiSize(15)))
			})
		}
	})
}

// sidebarToggle shows and hides the sidebar.
func (w *window) sidebarToggle() {
	tip := locales.HideSidebar()
	if !w.sidebarShown {
		tip = locales.ShowSidebar()
	}
	iconButton(iconSidebar, tip).OnClick(w.toggleSidebar)
}

func (w *window) toggleSidebar() {
	shown := !w.sidebarShown
	w.sidebarShown = shown
	w.sidebarShownV.Set(shown)
	if shown && w.sidebarWidth < sidebarMin {
		w.sidebarWidth = sidebarDefault
		w.sidebarWidthV.Set(w.sidebarWidth)
	}
	go state.SetLayout(w.sidebarWidth, shown)
}

// searchInput is a field filtering a list, as the search fields of
// macOS: a magnifying glass, the text, and a button clearing it, as Escape
// does. focus asks the field to take the focus, now or as the field is
// made for the tab shown.
func searchInput(query *ui.Signal[string], placeholder string, focus *ui.Signal[bool], changed func()) {
	box := ui.Row().Style(s.Height(28), s.Padding(0, 6, 0, 8), s.Gap(6), s.Radius(7), s.Background(colField),
		s.FocusWithin(s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Focus.Alpha(0.45)})))
	box.Children(func() {
		ui.Icon(iconSearch).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted))
		in := ui.TextInputBase(query).Placeholder(placeholder).Label(placeholder).
			Style(s.FontSize(uiSize(14)), s.Grow(1), s.MinWidth(0))
		in.OnChange(changed)
		if focus != nil {
			ui.Watch(focus.Get, func(on, _ bool) {
				if on {
					focus.Set(false)
					in.Focus()
				}
			})
		}
		in.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyEscape && query.Peek() != "" {
				query.Set("")
				changed()
				return true
			}
			return false
		})
		ui.Show(func() bool { return query.Get() != "" }, func() {
			clear := ui.ButtonBase().Style(s.Width(16), s.Height(16), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.TextMuted.Alpha(0.45)), s.Cursor(s.CursorPointer), s.Hover(s.Background(colHover))).Label(locales.SearchClear()).FocusRing(false)
			clear.OnClick(func() {
				query.Set("")
				changed()
			})
			clear.Children(func() {
				ui.Icon(iconClose).Style(s.FontSize(uiSize(10)), s.TextColor(s.Palette.Background))
			})
		})
	})
}

// iconButton is a button showing an icon alone, as in a toolbar.
func iconButton(svg *ui.SVG, tip string) ui.Element {
	b := ui.ButtonBase().Style(s.Width(28), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.Background(colHoverSoft)), s.Pressed(s.Background(colHover))).Label(tip).Tooltip(tip)
	b.Children(func() { ui.Icon(svg).Style(s.FontSize(uiSize(16))) })
	return b
}

// fileTree shows the changes' tree: the changed files, grouped and in
// their directories.
func (w *window) fileTree() {
	c := ui.Current()
	ui.Show(func() bool { return len(w.treeRowsV.Get()) == 0 }, func() {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
			ui.Text(func() string {
				msg := locales.NoChangedFiles()
				switch {
				case w.loadingV.Get() && len(w.filesV.Get()) == 0:
					msg = locales.LoadingDots()
				case strings.TrimSpace(w.filterV.Get()) != "":
					msg = locales.NoMatchingFiles()
				}
				return msg
			}).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
		})
	}, func() {
		w.tree(&treeView{
			Rows:   w.treeRowsV,
			Sel:    w.treeSelV,
			Scroll: w.treeScroll,
			List:   &w.treeList,
			Label:  locales.ChangedFiles(),
			Toggle: func(key string) {
				w.closedDirs[key] = !w.closedDirs[key]
				w.publishTree()
			},
			Choose: func(key string) {
				w.treeSel = key
				if w.treeSelV.Peek() != key {
					w.treeSelV.Set(key)
				}
				n := w.treeItems[key]
				// A submodule's row is a directory, but it stands for a change of
				// its own: choosing it shows its card, and the diff under it.
				if n != nil && (!n.dir || n.file >= 0) {
					w.toggleCommitOpen(false)
					w.revealFile(n.file)
				}
			},
			Menu: func(m *ui.Menu, key string) {
				n := w.treeItems[key]
				switch {
				case n == nil:
					return
				case n.file >= 0:
					// A file's row, or a submodule's gitlink.
					w.treePathMenu(c, m, w.files[n.file].Path)
				case n.path != "":
					w.treePathMenu(c, m, n.path)
				}
			},
		})
		// The keys choose through the list's own: a choice made so reveals
		// its file as a click does.
		ui.Watch(w.treeSelV.Get, func(key, prev string) {
			if key == w.treeSel || key == prev {
				return
			}
			w.treeSel = key
			if n := w.treeItems[key]; n != nil && (!n.dir || n.file >= 0) {
				w.revealFile(n.file)
			}
		})
	})
}

// historyView lists the commits of the History tab.
func (w *window) historyView(c *ui.Context) {
	list := ui.List(w.historyV, func(e historyEntry) string { return e.key }, func(e historyEntry, lr ui.ListRow) {
		row := ui.Row().Style(s.Gap(8), s.Padding(5, 8), s.Radius(6), s.Align(s.Start), s.Cursor(s.CursorPointer),
			// The chosen row's fill is the list's: the pointer adds
			// none over it.
			s.Dynamic(func() s.Attr {
				if lr.Selected() {
					return s.Of()
				}
				return s.Hover(s.Background(colChip))
			}))
		row.Label(e.label)
		// The list chooses a row as the pointer goes down; a click
		// shows it, as a press on it already does.
		lr.Element().OnClick(func() {
			if e.local {
				w.setSource(w.launchWorkTree())
			} else {
				w.setSource(source{kind: sourceCommit, ref: e.key})
			}
		})
		if e.local {
			row.Children(func() {
				ui.Text(locales.LocalLabel()).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.TextColor(pal.ref), s.Width(56), s.NoShrink(true))
				ui.Text(locales.UncommittedChanges()).Style(s.FontSize(uiSize(13)), s.SingleLine(true), s.Grow(1))
			})
			return
		}
		row.Children(func() {
			ui.Text(e.short).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.TextColor(pal.ref), s.Width(56), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(e.subject).Style(s.FontSize(uiSize(13)), s.SingleLine(true)).Tooltip(e.subject)
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Text(e.author).Style(s.FontSize(uiSize(10)), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
					ui.Text(e.when).Style(s.FontSize(uiSize(10)), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).Tooltip(e.full)
				})
			})
		})
	}).Select(w.historySelV).
		Style(s.Grow(1), s.Padding(2, 8), s.Gap(1)).Label(locales.ViewHistory())
	w.historyList = list
	list.TrackScroll(w.historyScroll)
	list.FocusRing(false)
	if w.focusHistory {
		w.focusHistory = false
		list.AutoFocus()
	}
	list.Children(func() {
		ui.Show(func() bool { return len(w.historyV.Get()) == 0 }, func() {
			ui.Text(locales.NoMatchingCommits()).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted), s.Padding(12))
		})
	})
	// More commits load well before the end comes into view, so that
	// scrolling does not stop there.
	list.NearEnd(historyPage / 2).EndReached(func(last int) {
		if w.historyFilter == "" && w.historyMore && !w.historyLoading {
			w.historyLimit += historyPage
			w.loadHistory()
		}
	})
	ui.Watch(w.historySelV.Get, func(key, prev string) {
		if key == prev {
			return
		}
		for _, e := range w.historyV.Peek() {
			if e.key != key {
				continue
			}
			if e.local {
				w.setSource(w.launchWorkTree())
			} else {
				w.setSource(source{kind: sourceCommit, ref: e.key})
			}
			return
		}
	})
}

// commitTime is how a commit's time shows, as of a minute.
type commitTime struct {
	at        time.Time
	ago, full string
}

// launchWorkTree is the source of uncommitted changes: the work tree, or
// its comparison with a branch when the window was opened on one.
func (w *window) launchWorkTree() source {
	if w.launch.kind == sourceBranch {
		return w.launch
	}
	return source{kind: sourceWorkingTree}
}

// relativeTime writes how long ago t was: just now, 5m ago, 3d ago; ""
// for no time.
func relativeTime(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return locales.TimeNow()
	case d < time.Hour:
		return locales.TimeMinutes(fmt.Sprint(int(d / time.Minute)))
	case d < 24*time.Hour:
		return locales.TimeHours(fmt.Sprint(int(d / time.Hour)))
	case d < 30*24*time.Hour:
		return locales.TimeDays(fmt.Sprint(int(d / (24 * time.Hour))))
	case d < 365*24*time.Hour:
		return locales.TimeMonths(fmt.Sprint(int(d / (30 * 24 * time.Hour))))
	}
	return locales.TimeYears(fmt.Sprint(int(d / (365 * 24 * time.Hour))))
}

// footerInfo is what the sidebar's footer shows of the changes.
type footerInfo struct {
	adds, dels int
	total      bool // the total of the lines shows, on the changes' tab
	commit     bool // the Commit button shows
}

// footerInfoOf reads the signals the footer's total and Commit button
// follow: the files shown, the tab, the source and the find bar.
func (w *window) footerInfoOf() footerInfo {
	files := w.filesV.Get()
	tab := w.tabV.Get()
	src := w.sourceV.Get()
	w.filterV.Get()
	w.findingV.Get()
	w.queryV.Get()
	w.matchesV.Get()
	info := footerInfo{commit: tab == 0 && src.kind == sourceWorkingTree && len(files) > 0}
	counted := false
	for i := range files {
		f := files[i]
		if w.fileVisible(i) && f.NestedIn == "" && countable(f) {
			info.adds += f.Additions
			info.dels += f.Deletions
			counted = true
		}
	}
	info.total = counted && tab == 0
	return info
}

// sidebarFooter shows the total of the changes, and the Commit button.
func (w *window) sidebarFooter(c *ui.Context) {
	// The Files tab says how many files the filter matches, and how many of
	// them the tree holds.
	ui.Show(func() bool {
		return w.tabV.Get() == 2 && strings.TrimSpace(w.browse.filterV.Get()) != ""
	}, func() {
		ui.Row().Style(s.MinHeight(32), s.Padding(4, 10), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.cardBorder)).Children(func() {
			ui.Text(func() string {
				c := w.browse.countsV.Get()
				if c[1] < c[0] {
					return locales.FilesMatchesTruncated(fmt.Sprint(c[1]), fmt.Sprint(c[0]))
				}
				return locales.FilesMatches(c[0])
			}).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted))
		})
	})
	// The total and the Commit button follow the files, the tab and the
	// source shown.
	ui.Dynamic(func() {
		info := w.footerInfoOf()
		if !info.total && !info.commit {
			return
		}
		ui.Row().Style(s.MinHeight(40), s.Padding(6, 10), s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.cardBorder)).Children(func() {
			if info.total {
				tip := locales.TotalChangeTip(locales.AddedLines(info.adds) + ", " + locales.RemovedLines(info.dels))
				ui.Row().Style(s.Gap(6)).Tooltip(tip).Children(func() {
					ui.Text(locales.SidebarTotal()).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted))
					ui.Text("+"+thousands(info.adds)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(pal.addText))
					ui.Text("-"+thousands(info.dels)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(pal.delText))
				})
			}
			ui.Spacer()
			if info.commit {
				b := ui.Button("").Children(func() {
					ui.Icon(iconCommit).Style(s.FontSize(uiSize(14)))
					ui.Text(func() string {
						if w.commitOpenV.Get() {
							return "Review"
						}
						return locales.CommitTitle()
					}).Style(s.SingleLine(true))
				})
				b.OnClick(w.toggleCommit)
			}
		})
	})
}

// sidebarResizer is the edge of the sidebar the user drags.
func (w *window) sidebarResizer(c *ui.Context) {
	ui.Box().Style(s.Width(1), s.NoShrink(true), s.Background(pal.cardBorder)).Children(func() {
		handle := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(-4), s.Width(9), s.Cursor(s.CursorResizeEW))
		handle.Style(s.Hover(s.Background(colHoverSoft)))
		offset := ui.NewSignal(ui.Point{})
		handle.Draggable(offset, ui.DraggableOptions{
			Axis: s.Horizontal,
			OnDragEnd: func(p ui.Point) {
				offset.Set(ui.Point{})
				go state.SetLayout(w.sidebarWidth, w.sidebarShown)
			},
		})
		ui.WatchFunc(offset.Get, func(p, prev ui.Point) {
			// The sidebar's width follows the pointer.
			width := w.sidebarWidth + p.X
			switch {
			case width < sidebarCollapse:
				if w.sidebarShown {
					w.sidebarShown = false
					w.sidebarShownV.Set(false)
				}
			default:
				width = min(max(width, sidebarMin), sidebarMax)
				w.sidebarWidth = width
				w.sidebarWidthV.Set(width)
				if !w.sidebarShown {
					w.sidebarShown = true
					w.sidebarShownV.Set(true)
				}
			}
		}, nil)
	})
}

// fileIconRef is unused placeholder removed.
var _ = fileicon.For
