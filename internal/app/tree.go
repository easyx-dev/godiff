package app

import (
	"path/filepath"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/fileicon"
	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// treeRowKind is what a row of a sidebar tree stands for.
type treeRowKind uint8

const (
	treeRowFile treeRowKind = iota
	treeRowDir
	treeRowGroup
)

// treeRow is a row of a sidebar tree as it shows: the key of its item,
// how deep it is, and what it draws. It is a value the list compares, so
// that a row that changed is made again.
type treeRow struct {
	key   string
	depth int
	kind  treeRowKind
	// name is the name the row shows, and path the tooltip of a file.
	name string
	path string
	// branch and open are the arrow of a directory: it holds children,
	// and shows them.
	branch bool
	open   bool
	// icon is the icon of a file's kind or of a directory, and its color.
	icon      *ui.SVG
	iconColor s.Color
	// adds and dels are the lines changed, when counted.
	adds, dels int
	counts     bool
	// letter is the letter of a file's change, in the color it shows.
	letter      string
	letterColor s.Color
	// muted is whether the name shows muted: a file git ignores, a file
	// marked viewed.
	muted bool
	// tag is a submodule's, beside its name.
	tag bool
	// label names the row for assistive technology.
	label string
}

// treeView is a tree of the sidebar: the rows it shows, the row chosen,
// and what its rows do. Both trees of the app — the changes' and the work
// tree's — are built of it, and differ only in these.
type treeView struct {
	// Rows are the visible rows, Sel the key of the row chosen, and
	// Scroll keeps where the list is scrolled to.
	Rows   *ui.Signal[[]treeRow]
	Sel    *ui.Signal[string]
	Scroll *ui.ScrollState
	// Label names the tree, for assistive technology.
	Label string
	// List keeps the list element for the handlers.
	List **ui.ListElement[treeRow, string]
	// Menu fills a row's context menu, unless nil.
	Menu func(m *ui.Menu, key string)
	// Choose takes the row of a key: the user clicked it, or the keys
	// chose it.
	Choose func(key string)
	// Toggle opens or closes a directory's row.
	Toggle func(key string)
	// Focus asks the list to take the focus as it is made.
	Focus *bool
}

// tree draws a treeView: the rows with their arrows and the choice, the
// pointer, and the keys that open and close them.
func (w *window) tree(v *treeView) {
	list := ui.List(v.Rows, func(r treeRow) string { return r.key }, func(r treeRow, lr ui.ListRow) {
		row := ui.Row().Style(
			s.Height(28), s.Padding(0, 8, 0, 6+float32(r.depth)*14), s.Gap(5), s.Radius(6),
			s.MinWidth(0), s.Cursor(s.CursorPointer),
			// The chosen row's fill is the list's, in the accent while
			// the focus is on the tree: the pointer adds none over it.
			s.Dynamic(func() s.Attr {
				if lr.Selected() {
					return s.Of()
				}
				return s.Hover(s.Background(colChip))
			}),
		)
		row.Label(r.label)
		// The list chooses a row as the pointer goes down; the click,
		// as it lifts, opens or closes a directory and shows the row.
		rowEl := lr.Element()
		rowEl.OnClick(func() {
			if r.kind == treeRowDir && v.Toggle != nil && r.branch {
				v.Toggle(r.key)
			}
			if v.Choose != nil {
				v.Choose(r.key)
			}
		})
		if v.Menu != nil {
			rowEl.ContextMenu(func(m *ui.Menu) { v.Menu(m, r.key) })
		}
		row.Children(func() {
			ui.Box().Style(s.Width(14), s.Height(14), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				if r.branch {
					if r.open {
						ui.Icon(iconChevronDown).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
					} else {
						ui.Icon(iconChevronRight).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
					}
				}
			})
			switch r.kind {
			case treeRowGroup:
				ui.Icon(iconLayers).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted))
				ui.Text(r.name).Style(s.FontSize(uiSize(14)), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			case treeRowDir:
				ui.Icon(iconFolder).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted))
				dir := ui.Text(r.name).Style(s.FontSize(uiSize(14)), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				if r.muted {
					dir.Style(s.TextColor(s.Palette.TextMuted))
				}
			default:
				if r.icon != nil {
					ui.Icon(r.icon).Style(s.FontSize(uiSize(14)), s.TextColor(r.iconColor), s.NoShrink(true))
				}
				name := ui.Text(r.name).Style(s.FontSize(uiSize(14)), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				if r.path != "" {
					name.Tooltip(r.path)
				}
				if r.muted {
					name.Style(s.TextColor(s.Palette.TextMuted))
				}
				if r.tag {
					submoduleTag(false)
				}
				if r.counts && (r.adds > 0 || r.dels > 0) {
					tip := locales.AddedLines(r.adds) + ", " + locales.RemovedLines(r.dels)
					if r.adds > 0 {
						ui.Text("+"+compact(r.adds)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(10)), s.TextColor(pal.addText), s.NoShrink(true)).Tooltip(tip)
					}
					if r.dels > 0 {
						ui.Text("-"+compact(r.dels)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(10)), s.TextColor(pal.delText), s.NoShrink(true)).Tooltip(tip)
					}
				}
				if r.letter != "" {
					ui.Text(r.letter).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(r.letterColor),
						s.Width(12), s.TextAlign(s.Center), s.NoShrink(true))
				}
			}
		})
	}).Select(v.Sel).
		Style(s.Grow(1), s.Padding(2, 8), s.Gap(1)).Label(v.Label)
	*v.List = list
	list.TrackScroll(v.Scroll)
	list.FocusRing(false)
	if v.Focus != nil && *v.Focus {
		*v.Focus = false
		list.AutoFocus()
	}
	// Left and right open and close directories; the list's own keys move
	// the choice.
	list.OnShortcut(0, ui.KeyRight, func() {
		for _, r := range v.Rows.Peek() {
			if r.key == v.Sel.Peek() {
				if r.kind == treeRowDir && r.branch && !r.open && v.Toggle != nil {
					v.Toggle(r.key)
				}
				return
			}
		}
	})
	list.OnShortcut(0, ui.KeyLeft, func() {
		rows := v.Rows.Peek()
		at := -1
		for i, r := range rows {
			if r.key == v.Sel.Peek() {
				at = i
				break
			}
		}
		if at < 0 {
			return
		}
		r := rows[at]
		if r.kind == treeRowDir && r.branch && r.open && v.Toggle != nil {
			v.Toggle(r.key)
			return
		}
		// To the directory holding it.
		for j := at - 1; j >= 0; j-- {
			if rows[j].depth < r.depth {
				v.Sel.Set(rows[j].key)
				return
			}
		}
	})
}

// treePathMenu fills a tree row's menu with the ways to show its path:
// in the file manager, and copied, relative to the repository's root or
// absolute.
func (w *window) treePathMenu(c *ui.Context, m *ui.Menu, path string) {
	if path == "" {
		return
	}
	abs, err := w.repo.AbsPath(path)
	m.Item(fileManagerLabel()).Disabled(err != nil).OnClick(func() { revealInFileManager(abs) })
	m.Separator()
	toast := func() { c.Toast(locales.CopiedFile(filepath.Base(path))) }
	m.Item(locales.CopyRelativePath()).OnClick(func() {
		c.WriteClipboard(path)
		toast()
	})
	m.Item(locales.CopyAbsolutePath()).Disabled(err != nil).OnClick(func() {
		c.WriteClipboard(abs)
		toast()
	})
}

// fileIconSVG is the icon of a file's kind, and its color.
func fileIconSVG(f *fileState) (*ui.SVG, s.Color) {
	if f.Directory || f.Submodule {
		return iconFolder, s.Palette.TextMuted
	}
	if f.kind == nil {
		f.kind = fileicon.For(f.Path)
	}
	return f.kind.SVG, f.kind.Color
}

// pathIcon is the icon of a file's kind, by its path.
func pathIcon(path string) (*ui.SVG, s.Color) {
	kind := fileicon.For(path)
	return kind.SVG, kind.Color
}

// treeFileRow is the row of a file in a tree: its icon, name, counts and
// the letter of its change.
func (w *window) treeFileRow(f *fileState, label, tooltip string, sel, focused, dim bool) treeRow {
	r := treeRow{key: "", kind: treeRowFile, name: label, path: tooltip, label: label}
	icon, color := fileIconSVG(f)
	r.icon, r.iconColor = icon, color
	viewed := w.isViewed(f)
	r.muted = !(sel && focused) && (dim || viewed)
	r.tag = f.Submodule
	if countable(f) {
		r.counts, r.adds, r.dels = true, f.Additions, f.Deletions
	}
	r.letter = statusLetter(f)
	r.letterColor = statusColor(f.Status)
	if sel && focused {
		r.letterColor = s.Palette.AccentText
	} else if viewed {
		r.letterColor = s.Palette.TextMuted
	} else if w.reloaded[f.Path] {
		r.letterColor = pal.ref
	}
	return r
}

// statusColor is the color of a file's status letter.
func statusColor(st diff.Status) s.Color {
	switch st {
	case diff.Added, diff.Untracked:
		return pal.addBar
	case diff.Deleted:
		return pal.delBar
	case diff.Renamed, diff.Copied:
		return s.Palette.Accent
	case diff.Conflict:
		return s.Palette.Danger
	}
	return pal.attention
}
