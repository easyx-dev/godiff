package app

import (
	"path/filepath"
	"time"

	"github.com/easyx-dev/godiff/internal/fileicon"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo/ui"
)

// treeRow is a row of a sidebar tree as it shows: the key of its item and
// how deep it is.
type treeRow struct {
	key   string
	depth int
}

// treeView is a tree of the sidebar: the rows it shows, the row chosen,
// and what its rows are and do. Both trees of the app — the changes' and
// the work tree's — are built of it, and differ only in these.
type treeView struct {
	// Rows are the visible rows, Sel the key of the row chosen, and List
	// the list drawing them.
	Rows []treeRow
	Sel  *string
	List *ui.ListState
	// Name is the label of a key, for assistive technology.
	Name func(key string) string
	// Dir, Branch and Open say what a key is: a directory, holding
	// children, and open.
	Dir, Branch, Open func(key string) bool
	// Toggle opens or closes a directory, and Choose takes the row i.
	Toggle func(key string)
	Choose func(i int)
	// Again chooses the row chosen already when a press lands on it, as
	// the commit view's files do.
	Again bool
	// Row draws a row's content after its arrow.
	Row func(c *ui.Context, i int, selected, focused bool)
	// Menu fills a row's context menu, unless nil.
	Menu func(m *ui.Menu, key string)
	// Label names the tree, for assistive technology.
	Label string
}

// tree draws a treeView: the rows with their arrows and the choice,
// the pointer, and the keys that move, open and close them.
func (w *window) tree(c *ui.Context, v *treeView) {
	t := c.Theme()
	rows := v.Rows
	v.List.Key = func(i int) any { return rows[i].key }
	v.List.Label = func(i int) string { return v.Name(rows[i].key) }
	ui.List(c, v.List, len(rows), func(i int) {
		focused := v.List.FocusWithin(c)
		key := rows[i].key
		selected := key == *v.Sel
		row := ui.Row(c).Height(28).Padding(0, 8, 0, 6+float32(rows[i].depth)*14).Gap(5).Radius(6).MinWidth(0).Cursor(ui.CursorPointer)
		if v.Menu != nil {
			row.ContextMenu(func(m *ui.Menu) { v.Menu(m, key) })
		}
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
		if row.Pressed() && (!selected || v.Again) {
			v.Choose(i)
		}
		if row.Clicked() {
			// A directory discloses on release, as the pointer leaves it.
			if v.Dir(key) {
				v.Toggle(key)
			}
			v.Choose(i)
		}
		muted := t.TextMuted
		if selected && focused {
			muted = t.AccentText.Alpha(0.8)
		}
		row.TextColor(textColor).Children(func() {
			ui.Box(c).Size(14, 14).Center().Shrink(0).Children(func() {
				if v.Dir(key) && v.Branch(key) {
					ic := ui.Icon(c, iconChevronDown).FontSize(uiSize(13)).TextColor(muted)
					target := float32(0)
					if !v.Open(key) {
						target = -90
					}
					ic.Rotate(ic.Animate("rot", target, 150*time.Millisecond))
				}
			})
			v.Row(c, i, selected, focused)
		})
	}).Grow(1).Padding(2, 8).Gap(1).Focusable().FocusRing(false).Label(v.Label)

	// The keys move the choice, open and close directories.
	at := -1
	for i, r := range rows {
		if r.key == *v.Sel {
			at = i
		}
	}
	move := func(i int) {
		if i >= 0 && i < len(rows) {
			v.Choose(i)
			v.List.ScrollIntoView(i)
		}
	}
	if v.List.Shortcut(c, 0, ui.KeyDown) {
		move(at + 1)
	}
	if v.List.Shortcut(c, 0, ui.KeyUp) {
		move(max(at-1, 0))
	}
	if v.List.Shortcut(c, 0, ui.KeyHome) {
		move(0)
	}
	if v.List.Shortcut(c, 0, ui.KeyEnd) {
		move(len(rows) - 1)
	}
	if at >= 0 {
		key := rows[at].key
		if v.List.Shortcut(c, 0, ui.KeyRight) && v.Dir(key) {
			if !v.Open(key) {
				v.Toggle(key)
			} else {
				move(at + 1)
			}
		}
		if v.List.Shortcut(c, 0, ui.KeyLeft) {
			if v.Dir(key) && v.Open(key) {
				v.Toggle(key)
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

// treePathMenu fills a tree row's menu with the ways to show its path:
// in the file manager, and copied, relative to the repository's root or
// absolute.
func (w *window) treePathMenu(c *ui.Context, m *ui.Menu, path string) {
	if path == "" {
		return
	}
	abs, err := w.repo.AbsPath(path)
	if m.Item(fileManagerLabel()).Disabled(err != nil).Chosen() {
		revealInFileManager(abs)
	}
	m.Separator()
	toast := func() { c.Toast(locales.CopiedFile(filepath.Base(path))) }
	if m.Item(locales.CopyRelativePath()).Chosen() {
		c.WriteClipboard(path)
		toast()
	}
	if m.Item(locales.CopyAbsolutePath()).Disabled(err != nil).Chosen() {
		c.WriteClipboard(abs)
		toast()
	}
}

// treeFile is what a file's row shows, past the tree's arrow.
type treeFile struct {
	Label   string            // the name it shows
	Tooltip string            // what its pointer says
	Icon    func() ui.Element // its icon, a folder for a submodule
	Change  *fileState        // the change it has, nil for a file that did not change
	Dim     bool              // whether git's ignore rules match it
	Tag     func()            // drawn between its name and its counts
	Counts  bool              // whether its +N -M line counts show
}

// treeFileRow draws a file's row after the tree's arrow: its icon and name,
// what its tag adds, its line counts when asked for, and the letter of its
// change. A file git ignores, and one marked viewed, show dimmed, unless
// the row is chosen and the tree has the focus.
func (w *window) treeFileRow(c *ui.Context, pal *palette, f treeFile, selected, focused bool) {
	t := c.Theme()
	muted := t.TextMuted
	if selected && focused {
		muted = t.AccentText.Alpha(0.8)
	}
	viewed := f.Change != nil && w.isViewed(f.Change)
	dim := !(selected && focused) && (f.Dim || viewed)
	if f.Icon != nil {
		icon := f.Icon()
		if dim || selected && focused {
			icon.TextColor(muted)
		}
	}
	name := ui.Text(c, f.Label).FontSize(uiSize(14)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
	if f.Tooltip != "" {
		name.Tooltip(f.Tooltip)
	}
	if dim {
		name.TextColor(t.TextMuted)
	}
	if f.Tag != nil {
		f.Tag()
	}
	if ch := f.Change; ch != nil && f.Counts && countable(ch) && (ch.Additions > 0 || ch.Deletions > 0) {
		// A side that counted no line is left out, and each of the counts
		// takes the color of the lines it counts, muted as the row is.
		add, del := pal.addText, pal.delText
		if dim || selected && focused {
			add, del = muted, muted
		}
		tip := locales.AddedLines(ch.Additions) + ", " + locales.RemovedLines(ch.Deletions)
		if ch.Additions > 0 {
			ui.Text(c, "+"+compact(ch.Additions)).Font(w.codeFont()).FontSize(uiSize(10)).TextColor(add).
				Shrink(0).Tooltip(tip)
		}
		if ch.Deletions > 0 {
			ui.Text(c, "-"+compact(ch.Deletions)).Font(w.codeFont()).FontSize(uiSize(10)).TextColor(del).
				Shrink(0).Tooltip(tip)
		}
	}
	if ch := f.Change; ch != nil {
		letter := statusColor(ch.Status, pal, t)
		switch {
		case selected && focused:
			letter = t.AccentText
		case viewed:
			letter = t.TextMuted
		case w.reloaded[ch.Path]:
			letter = pal.ref
		}
		ui.Text(c, statusLetter(ch)).Font(w.codeFont()).FontSize(uiSize(12)).TextColor(letter).
			Width(12).TextAlign(ui.Center).Shrink(0).Tooltip(ch.Status.Label())
	}
}

// treeDirRow draws a directory's row after the tree's arrow: its folder
// and its name, dimmed when git's ignore rules match the directory.
func treeDirRow(c *ui.Context, name string, muted ui.Color, dim bool) {
	ui.Icon(c, iconFolder).FontSize(uiSize(14)).TextColor(muted)
	row := ui.Text(c, name).FontSize(uiSize(14)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
	if dim {
		row.TextColor(muted)
	}
}

// pathIcon is the icon of a file's kind, in its color.
func pathIcon(c *ui.Context, path string) ui.Element {
	kind := fileicon.For(path)
	return ui.Icon(c, kind.SVG).FontSize(uiSize(14)).TextColor(kind.Color(c.Theme().Dark)).Shrink(0)
}
