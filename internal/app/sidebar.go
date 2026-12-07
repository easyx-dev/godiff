package app

import (
	"fmt"
	"log"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/godiff/internal/diff"
	"github.com/egoist/godiff/internal/git"
	"github.com/egoist/godiff/locales"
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

// statusColor is the color of a file's status letter.
func statusColor(s diff.Status, pal *palette, t *ui.Theme) ui.Color {
	switch s {
	case diff.Added, diff.Untracked:
		return pal.addBar
	case diff.Deleted:
		return pal.delBar
	case diff.Renamed, diff.Copied:
		return t.Accent
	case diff.Conflict:
		return t.Danger
	}
	return pal.attention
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
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// countable reports whether a file's lines were counted.
func countable(f *fileState) bool {
	return !f.Binary && !f.Directory && !f.TooLarge
}

func (w *window) sidebar(c *ui.Context) {
	t := c.Theme()
	pal := paletteFor(t)
	bar := c.TitleBar()
	sidebarRight := w.settings.SidebarPosition == "right"
	left, right := max(bar.Left+6, 10), float32(10)
	if sidebarRight {
		left, right = 10, max(bar.Right+6, 10)
	}
	ui.Column(c).Width(w.sidebarWidth).Shrink(0).Background(w.sidebarBg(t)).Children(func() {
		// The title bar, under the window controls: the views of the
		// sidebar and its toggle, centered on the window controls. They
		// keep to the right, clear of the traffic lights, on macOS, and
		// to the left elsewhere, where the window buttons are on the right.
		mac := runtime.GOOS == "darwin"
		ui.Row(c).Height(titleBarHeight).Padding(0, right, 0, left).Gap(6).DragWindow().Children(func() {
			if mac {
				ui.Spacer(c)
			}
			if w.tabControl(c) {
				w.commitOpen = false
			}
			w.sidebarToggle(c)
			if !mac {
				ui.Spacer(c)
			}
		})
		ui.Column(c).Padding(2, 10, 8).Children(func() {
			switch w.tab {
			case 0:
				if searchInput(c, &w.filter, locales.FilterFiles(), &w.filterFocus, &w.typing) {
					w.matchesFor = "\x00"
					w.buildTree()
					w.rowsDirty = true
				}
			case 1:
				searchInput(c, &w.historyFilter, locales.FilterHistory(), &w.filterFocus, &w.typing)
			}
		})
		switch w.tab {
		case 0:
			w.fileTree(c)
		case 1:
			w.historyView(c)
		}
		w.sidebarFooter(c, pal)
	})
}

// sidebarBg is the sidebar's background: none on macOS, where the
// window's material shows through, else the theme's surface.
func (w *window) sidebarBg(t *ui.Theme) ui.Color {
	if runtime.GOOS == "darwin" && w.win != nil {
		return ui.Transparent
	}
	return paletteFor(t).sidebarBg
}

// titleBarHeight is the height of the bars along the top, which centers
// their controls on the traffic lights of a window with an inset title bar.
const titleBarHeight = 52

// tabControl switches the sidebar between the files and the history, and
// reports a switch.
func (w *window) tabControl(c *ui.Context) bool {
	t := c.Theme()
	pal := paletteFor(t)
	type item struct {
		icon *ui.SVG
		name string
	}
	items := []item{{iconTree, locales.FilesTab()}, {iconHistory, locales.HistoryTab()}}
	seg := ui.SegmentedBase(c, &w.tab, len(items))
	seg.Track.Padding(2).Gap(2).Radius(8).Background(colTrackStrong).Label(locales.SettingsSidebar()).Children(func() {
		for i, it := range items {
			s := seg.Segment(i).Size(30, 24).Radius(6).Center().Label(it.name).Tooltip(it.name).TextColor(t.TextMuted).Cursor(ui.CursorPointer)
			if i == w.tab {
				s.Background(pal.headerBg).Shadow(0, 1, 2, 0, colShadowSoft).TextColor(t.Text)
			}
			s.Children(func() { ui.Icon(c, it.icon).FontSize(uiSize(15)) })
		}
	})
	return seg.Track.Changed()
}

// sidebarToggle shows and hides the sidebar.
func (w *window) sidebarToggle(c *ui.Context) {
	tip := locales.HideSidebar()
	if !w.sidebarShown {
		tip = locales.ShowSidebar()
	}
	if iconButton(c, iconSidebar, tip).Clicked() {
		w.toggleSidebar()
	}
}

func (w *window) toggleSidebar() {
	w.sidebarShown = !w.sidebarShown
	if w.sidebarShown && w.sidebarWidth < sidebarMin {
		w.sidebarWidth = sidebarDefault
	}
	go state.SetLayout(w.sidebarWidth, w.sidebarShown)
}

// searchInput is a field filtering a list, as the search fields of
// macOS: a magnifying glass, the text, and a button clearing it, as Escape
// does. It reports a change.
func searchInput(c *ui.Context, query *string, placeholder string, focus *bool, typing *bool) bool {
	t := c.Theme()
	changed := false
	box := ui.Row(c).Height(28).Padding(0, 6, 0, 8).Gap(6).Radius(7).Background(colField)
	box.Children(func() {
		ui.Icon(c, iconSearch).FontSize(uiSize(14)).TextColor(t.TextMuted)
		in := ui.TextInputBase(c, query).Placeholder(placeholder).Label(placeholder).FontSize(uiSize(14)).Grow(1).MinWidth(0)
		if *focus {
			in.Focus()
			*focus = false
		}
		if in.Changed() {
			changed = true
		}
		if in.Focused() {
			box.Shadow(0, 0, 0, 3, t.Focus.Alpha(0.45))
			*typing = true
		}
		if *query != "" {
			clear := ui.ButtonBase(c).Size(16, 16).Radius(8).Center().Background(t.TextMuted.Alpha(0.45)).Label(locales.SearchClear()).FocusRing(false).Cursor(ui.CursorPointer)
			clear.Children(func() { ui.Icon(c, iconClose).FontSize(uiSize(10)).TextColor(t.Background) })
			if clear.Clicked() || in.Shortcut(0, ui.KeyEscape) {
				*query = ""
				changed = true
			}
		}
	})
	return changed
}

// iconButton is a button showing an icon alone, as in a toolbar.
func iconButton(c *ui.Context, svg *ui.SVG, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(28, 28).Radius(7).Center().Label(tip).Tooltip(tip).TextColor(t.TextMuted).Cursor(ui.CursorPointer)
	if b.Pressed() {
		b.Background(colHover)
	} else if b.Hovered() {
		b.Background(colHoverSoft)
	}
	b.Children(func() { ui.Icon(c, svg).FontSize(uiSize(16)) })
	return b
}

// treeRow is a row of the file tree as it shows: an item and its depth.
type treeRow struct {
	key   string
	depth int
}

// visibleTree lists the rows of the tree, inside the directories open.
func (w *window) visibleTree() []treeRow {
	var rows []treeRow
	var walk func(keys []string, depth int)
	walk = func(keys []string, depth int) {
		for _, k := range keys {
			rows = append(rows, treeRow{k, depth})
			if n := w.treeItems[k]; n != nil && n.dir && !w.closedDirs[k] {
				walk(n.children, depth+1)
			}
		}
	}
	walk(w.treeRoots, 0)
	return rows
}

func (w *window) fileTree(c *ui.Context) {
	t := c.Theme()
	pal := paletteFor(t)
	if len(w.treeRoots) == 0 {
		ui.Column(c).Grow(1).Center().Padding(16).Children(func() {
			msg := locales.NoChangedFiles()
			switch {
			case w.loading && len(w.files) == 0:
				msg = locales.LoadingDots()
			case strings.TrimSpace(w.filter) != "":
				msg = locales.NoMatchingFiles()
			}
			ui.Text(c, msg).FontSize(uiSize(13)).TextColor(t.TextMuted)
		})
		return
	}
	rows := w.visibleTree()
	w.treeRows = rows
	choose := func(key string) {
		w.treeSel = key
		// A submodule's row is a directory, but it stands for a change of
		// its own: choosing it shows its card, and the diff under it.
		if n := w.treeItems[key]; n != nil && (!n.dir || n.file >= 0) {
			w.commitOpen = false
			w.revealFile(n.file)
		}
	}
	w.treeList.Key = func(i int) any { return rows[i].key }
	w.treeList.Label = func(i int) string {
		if n := w.treeItems[rows[i].key]; n != nil {
			return n.name
		}
		return ""
	}
	ui.List(c, &w.treeList, len(rows), func(i int) {
		focused := w.treeList.FocusWithin(c)
		key := rows[i].key
		n := w.treeItems[key]
		if n == nil {
			return
		}
		selected := key == w.treeSel
		row := ui.Row(c).Height(28).Padding(0, 8, 0, 6+float32(rows[i].depth)*14).Gap(5).Radius(6).MinWidth(0).Cursor(ui.CursorPointer)
		textColor := t.Text
		switch {
		case selected && focused:
			row.Background(t.Accent)
			textColor = t.AccentText
		case selected:
			row.Background(colRowHover)
		case row.Hovered():
			row.Background(colChip)
		}
		if row.Pressed() && (!selected || w.commitOpen) {
			choose(key)
		}
		if row.Clicked() {
			if n.dir {
				// A submodule's row discloses the changes of its own, as
				// any directory does.
				w.closedDirs[key] = !w.closedDirs[key]
			}
			choose(key)
		}
		muted := t.TextMuted
		if selected && focused {
			muted = t.AccentText.Alpha(0.8)
		}
		row.TextColor(textColor).Children(func() {
			arrow := ui.Box(c).Size(14, 14).Center().Shrink(0)
			if n.dir {
				if len(n.children) > 0 {
					arrow.Children(func() {
						ic := ui.Icon(c, iconChevronDown).FontSize(uiSize(13)).TextColor(muted)
						target := float32(0)
						if w.closedDirs[key] {
							target = -90
						}
						ic.Rotate(ic.Animate("rot", target, 150*time.Millisecond))
					})
				}
				if n.file >= 0 {
					// A submodule: its gitlink, with the changes of its own
					// under it, as a file of the review.
					f := w.files[n.file]
					viewed := w.isViewed(f)
					icon := fileIcon(c, f, uiSize(14))
					if selected && focused {
						icon.TextColor(muted)
					}
					name := ui.Text(c, n.name).FontSize(uiSize(14)).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(n.name)
					if viewed && !(selected && focused) {
						name.TextColor(t.TextMuted)
					}
					submoduleTag(c, true, selected && focused)
					if countable(f) && (f.Additions > 0 || f.Deletions > 0) {
						ui.Textf(c, "+%s -%s", compact(f.Additions), compact(f.Deletions)).
							Font(w.codeFont()).FontSize(uiSize(10)).TextColor(muted).Shrink(0)
					}
					letter := statusColor(f.Status, pal, t)
					switch {
					case selected && focused:
						letter = t.AccentText
					case viewed:
						letter = t.TextMuted
					case w.reloaded[f.Path]:
						letter = pal.ref
					}
					ui.Text(c, statusLetter(f)).Font(w.codeFont()).FontSize(uiSize(12)).TextColor(letter).
						Width(12).TextAlign(ui.Center).Shrink(0).Tooltip(f.Status.Label())
					return
				}
				if n.group >= 0 && n.group < len(w.groups) {
					g := &w.groups[n.group]
					ui.Icon(c, iconLayers).FontSize(uiSize(14)).TextColor(muted)
					ui.Text(c, n.name).FontSize(uiSize(14)).FontWeight(600).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(g.summary)
					ui.Textf(c, "%d", w.treeCount(key)).Font(w.codeFont()).FontSize(uiSize(10)).TextColor(muted).Shrink(0)
					return
				}
				ui.Icon(c, iconFolder).FontSize(uiSize(14)).TextColor(muted)
				ui.Text(c, n.name).FontSize(uiSize(14)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				return
			}
			f := w.files[n.file]
			viewed := w.isViewed(f)
			icon := fileIcon(c, f, uiSize(14))
			if selected && focused {
				icon.TextColor(muted)
			}
			name := ui.Text(c, n.name).FontSize(uiSize(14)).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(n.name)
			if viewed && !(selected && focused) {
				name.TextColor(t.TextMuted)
			}
			if countable(f) && (f.Additions > 0 || f.Deletions > 0) {
				ui.Textf(c, "+%s -%s", compact(f.Additions), compact(f.Deletions)).
					Font(w.codeFont()).FontSize(uiSize(10)).TextColor(muted).Shrink(0).
					Tooltip(locales.AddedLines(f.Additions) + ", " + locales.RemovedLines(f.Deletions))
			}
			letter := statusColor(f.Status, pal, t)
			switch {
			case selected && focused:
				letter = t.AccentText
			case viewed:
				letter = t.TextMuted
			case w.reloaded[f.Path]:
				letter = pal.ref
			}
			ui.Text(c, statusLetter(f)).Font(w.codeFont()).FontSize(uiSize(12)).TextColor(letter).
				Width(12).TextAlign(ui.Center).Shrink(0).Tooltip(f.Status.Label())
		})
	}).Grow(1).Padding(2, 8).Gap(1).Focusable().FocusRing(false).Label(locales.ChangedFiles())

	// The keys move the choice, open and close directories.
	at := -1
	for i, r := range rows {
		if r.key == w.treeSel {
			at = i
		}
	}
	move := func(i int) {
		if i >= 0 && i < len(rows) {
			choose(rows[i].key)
			w.treeList.ScrollIntoView(i)
		}
	}
	if w.treeList.Shortcut(c, 0, ui.KeyDown) {
		move(at + 1)
	}
	if w.treeList.Shortcut(c, 0, ui.KeyUp) {
		move(max(at-1, 0))
	}
	if w.treeList.Shortcut(c, 0, ui.KeyHome) {
		move(0)
	}
	if w.treeList.Shortcut(c, 0, ui.KeyEnd) {
		move(len(rows) - 1)
	}
	if at >= 0 {
		n := w.treeItems[rows[at].key]
		if w.treeList.Shortcut(c, 0, ui.KeyRight) && n != nil && n.dir {
			if w.closedDirs[rows[at].key] {
				w.closedDirs[rows[at].key] = false
			} else {
				move(at + 1)
			}
		}
		if w.treeList.Shortcut(c, 0, ui.KeyLeft) {
			if n != nil && n.dir && !w.closedDirs[rows[at].key] {
				w.closedDirs[rows[at].key] = true
			} else {
				// To the directory holding it.
				for j := at - 1; j >= 0; j-- {
					if rows[j].depth < rows[at].depth {
						move(j)
						break
					}
				}
			}
		}
	}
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
	key := "f:" + w.files[i].Path
	if w.treeSel == key {
		return
	}
	w.treeSel = key
	// The directories holding it open, and its group.
	for k, n := range w.treeItems {
		if !n.dir || !w.closedDirs[k] {
			continue
		}
		if (n.group >= 0 && n.group == w.files[i].group) || (n.path != "" && strings.HasPrefix(w.files[i].Path, n.path+"/")) {
			w.closedDirs[k] = false
		}
	}
	for r, row := range w.visibleTree() {
		if row.key == key {
			w.treeList.ScrollIntoView(r)
			return
		}
	}
}

// historyView lists the commits of the History tab.
func (w *window) historyView(c *ui.Context) {
	t := c.Theme()
	pal := paletteFor(t)
	q := strings.ToLower(strings.TrimSpace(w.historyFilter))
	type entry struct {
		local  bool
		commit *git.Commit
	}
	var entries []entry
	if q == "" {
		entries = append(entries, entry{local: true})
	}
	for i := range w.history {
		cm := &w.history[i]
		if q == "" || strings.Contains(strings.ToLower(cm.Subject), q) || strings.HasPrefix(cm.Hash, q) || strings.Contains(strings.ToLower(cm.Author), q) {
			entries = append(entries, entry{commit: cm})
		}
	}
	target := w.source
	current := -1
	for i, e := range entries {
		if (e.local && (target.kind == sourceWorkingTree || target.kind == sourceBranch)) || (e.commit != nil && target.kind == sourceCommit && target.ref == e.commit.Hash) {
			current = i
		}
	}
	open := func(i int) {
		if i < 0 || i >= len(entries) {
			return
		}
		w.commitOpen = false
		w.historyList.ScrollIntoView(i)
		if entries[i].local {
			w.setSource(w.launchWorkTree())
		} else {
			w.setSource(source{kind: sourceCommit, ref: entries[i].commit.Hash})
		}
	}
	w.historyList.Key = func(i int) any {
		if entries[i].local {
			return "local"
		}
		return entries[i].commit.Hash
	}
	w.historyList.Label = func(i int) string {
		if entries[i].local {
			return locales.UncommittedChanges()
		}
		return entries[i].commit.Subject
	}
	now := time.Now()
	list := ui.List(c, &w.historyList, len(entries), func(i int) {
		focused := w.historyList.FocusWithin(c) || w.focusHistory
		e := entries[i]
		row := ui.Row(c).Gap(8).Padding(5, 8).Radius(6).AlignItems(ui.Start).Role(ui.RoleButton).Cursor(ui.CursorPointer)
		if e.local {
			row.Label(locales.UncommittedChanges())
		} else {
			row.Label(e.commit.Subject)
		}
		muted, ref := t.TextMuted, pal.ref
		switch {
		case i == current && focused:
			row.Background(t.Accent).TextColor(t.AccentText)
			muted, ref = t.AccentText.Alpha(0.75), t.AccentText
		case i == current:
			row.Background(colRowHover)
		case row.Hovered():
			row.Background(colChip)
		}
		if (row.Pressed() || row.Clicked()) && i != current {
			if debugFrames {
				log.Printf("history row %d clicked", i)
			}
			open(i)
		}
		row.Children(func() {
			if e.local {
				ui.Text(c, locales.LocalLabel()).Font(w.codeFont()).FontSize(uiSize(13)).TextColor(ref).Width(56).Shrink(0)
				ui.Text(c, locales.UncommittedChanges()).FontSize(uiSize(13)).SingleLine().Grow(1)
				return
			}
			cm := e.commit
			when := w.commitTimes[cm.Hash]
			if when.at != now.Truncate(time.Minute) {
				// Formatted once a minute, rather than every frame.
				when = commitTime{at: now.Truncate(time.Minute), ago: relativeTime(now, cm.Time), full: cm.Time.Format("Mon Jan 2 15:04:05 2006")}
				w.commitTimes[cm.Hash] = when
			}
			ui.Text(c, cm.Short).Font(w.codeFont()).FontSize(uiSize(13)).TextColor(ref).Width(56).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, cm.Subject).FontSize(uiSize(13)).SingleLine().Tooltip(cm.Subject)
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, cm.Author).FontSize(uiSize(10)).SingleLine().TextColor(muted).Grow(1).MinWidth(0)
					ui.Text(c, when.ago).FontSize(uiSize(10)).TextColor(muted).Shrink(0).Tooltip(when.full)
				})
			})
		})
	}).Grow(1).Padding(2, 8).Gap(1).Focusable().FocusRing(false).Label(locales.ViewHistory())
	if w.focusHistory && w.historyList.Focus(c) {
		w.focusHistory = false
	}
	list.Children(func() {
		if len(entries) == 0 {
			ui.Text(c, locales.NoMatchingCommits()).FontSize(uiSize(13)).TextColor(t.TextMuted).Padding(12)
		}
	})
	if w.historyList.Shortcut(c, 0, ui.KeyDown) {
		open(current + 1)
	}
	if w.historyList.Shortcut(c, 0, ui.KeyUp) {
		open(max(current-1, 0))
	}
	// More commits load well before the end comes into view, so that
	// scrolling does not stop there.
	if q == "" && w.historyMore && !w.historyLoading {
		if _, last := w.historyList.Visible(); last >= len(entries)-historyPage/2 {
			w.historyLimit += historyPage
			w.loadHistory()
		}
	}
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

// sidebarFooter shows the total of the changes, and the Commit button.
func (w *window) sidebarFooter(c *ui.Context, pal *palette) {
	t := c.Theme()
	adds, dels, counted := 0, 0, false
	for i, f := range w.files {
		if w.fileVisible(i) && f.NestedIn == "" && countable(f) {
			adds += f.Additions
			dels += f.Deletions
			counted = true
		}
	}
	canCommit := w.tab == 0 && w.source.kind == sourceWorkingTree && len(w.files) > 0
	if !(counted && w.tab == 0) && !canCommit {
		return
	}
	ui.Row(c).MinHeight(40).Padding(6, 10).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(pal.cardBorder).Children(func() {
		if counted && w.tab == 0 {
			ui.Row(c).Gap(6).Tooltip(locales.TotalChangeTip(locales.AddedLines(adds) + ", " + locales.RemovedLines(dels))).Children(func() {
				ui.Text(c, locales.SidebarTotal()).FontSize(uiSize(12)).TextColor(t.TextMuted)
				ui.Text(c, "+"+thousands(adds)).Font(w.codeFont()).FontSize(uiSize(12)).TextColor(pal.addText)
				ui.Text(c, "-"+thousands(dels)).Font(w.codeFont()).FontSize(uiSize(12)).TextColor(pal.delText)
			})
		}
		ui.Spacer(c)
		if canCommit {
			label := locales.CommitTitle()
			if w.commitOpen {
				label = "Review"
			}
			b := ui.Button(c, "").Children(func() {
				ui.Icon(c, iconCommit).FontSize(uiSize(14))
				ui.Text(c, label).SingleLine()
			})
			if b.Clicked() {
				w.toggleCommit()
			}
		}
	})
}

// sidebarResizer is the edge of the sidebar the user drags.
func (w *window) sidebarResizer(c *ui.Context, pal *palette) {
	ui.Box(c).Width(1).Shrink(0).Background(pal.cardBorder).Children(func() {
		handle := ui.Box(c).Absolute().Top(0).Bottom(0).Left(-4).Width(9).Cursor(ui.CursorResizeEW)
		if dx, _, held := handle.Dragged(); held {
			w.dragWidth += dx
			switch {
			case w.dragWidth < sidebarCollapse:
				w.sidebarShown = false
			default:
				w.sidebarShown = true
				w.sidebarWidth = min(max(w.dragWidth, sidebarMin), sidebarMax)
			}
		} else {
			if w.dragWidth != 0 && w.dragWidth != w.sidebarWidth {
				go state.SetLayout(w.sidebarWidth, w.sidebarShown)
			}
			w.dragWidth = w.sidebarWidth
		}
	})
}
