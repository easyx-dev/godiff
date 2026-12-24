package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/highlight"
	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// cardRadius rounds the corners of the files' cards.
const cardRadius = 10

// textSpacing is the tracking of the interface's text, in DIPs.
const textSpacing = 0.6

// defaultCodeFont is the system's monospaced stack, as ZCode's desktop app
// names it.
const defaultCodeFont = `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", "Microsoft YaHei UI", "Microsoft YaHei", "PingFang SC", "Noto Sans CJK SC", monospace`

// codeFont is the family of the code.
func (w *window) codeFont() string {
	if w.settings.CodeFontFamily != "" {
		return w.settings.CodeFontFamily + ", monospace"
	}
	return defaultCodeFont
}

func (w *window) codeSize() float32 { return float32(w.settings.CodeFontSize) }

// lineHeight is the height of a line of code: the setting, or one and a
// half times the font size (21 at 14), as ZCode's leading does.
func (w *window) lineHeight() float32 {
	if h := w.settings.CodeLineHeight; h > 0 {
		return h
	}
	return float32(math.Round(float64(w.codeSize()) * 1.5))
}

// charWidth is the width of a column of code.
func (w *window) charWidth(c *ui.Context) float32 {
	key := fmt.Sprint(w.codeFont(), w.codeSize(), textSpacing)
	if w.charKey != key {
		lay := ui.ShapeText(strings.Repeat("0", 20), s.Of(s.Font(w.codeFont()), s.FontSize(w.codeSize()), s.LetterSpacing(textSpacing)), 0)
		w.charW, w.charKey = lay.Width/20, key
	}
	return w.charW
}

// fileMetrics are the widths a file's rows share: of its line numbers,
// and how far its lines go.
type fileMetrics struct {
	digits  int
	maxCols int
}

func (f *fileState) metrics() fileMetrics {
	if f.metricsDone {
		return f.metric
	}
	maxNum, maxCols := 0, 0
	for _, h := range f.Hunks {
		maxNum = max(maxNum, h.OldStart+h.OldLines, h.NewStart+h.NewLines)
		for _, l := range h.Lines {
			maxCols = max(maxCols, columns(l.Text))
		}
	}
	maxNum = max(maxNum, len(f.oldLines), len(f.newLines))
	if f.canExpand() {
		for _, l := range f.newLines {
			maxCols = max(maxCols, columns(l))
		}
		for _, l := range f.oldLines {
			maxCols = max(maxCols, columns(l))
		}
	}
	f.metric = fileMetrics{digits: max(len(fmt.Sprint(maxNum)), 2), maxCols: maxCols}
	f.metricsDone = f.loaded
	return f.metric
}

// diffList shows the files' cards, building the rows in view only.
func (w *window) diffSurface(c *ui.Context) {
	// A reloaded review returns to where it stood.
	w.restorePlace()
	// The code is one selectable surface: a drag crosses the lines built,
	// and Cmd+C copies them. The rows are not clickable or focusable, so
	// the selection reaches every line's text.
	ui.Column().Style(s.Grow(1), s.MinWidth(0)).Selectable().OnScroll(w.surfaceScroll).Children(func() {
		list := ui.List(w.rowsV, func(r row) rowKey { return w.key(&r) }, func(r row, lr ui.ListRow) { w.diffRow(c, r) }).
			Label(locales.DiffLabel()).RowStyle(s.Hover(s.Background(colHoverSoft)))
		w.diffListEl = list
		list.Style(s.Grow(1), s.Padding(0, 12, 24), s.Background(pal.appBg))
		list.TrackScroll(w.diffScroll)
		if w.focusList {
			w.focusList = false
			list.AutoFocus()
		}
		// The file at the top follows the scrolling, and the tree with it.
		ui.Watch(w.diffScroll.Y, func(y, prev float32) {
			w.syncCurrentFromScroll()
		})
		// The keys of the review: j and k move between the hunks, Escape
		// drops the choice, Alt+Z wraps, Shift+? lists the shortcuts.
		ui.Shortcut(0, ui.KeyJ, func() { w.nextHunk(1) })
		ui.Shortcut(ui.Ctrl, ui.KeyDown, func() { w.nextHunk(1) })
		ui.Shortcut(0, ui.KeyK, func() { w.nextHunk(-1) })
		ui.Shortcut(ui.Ctrl, ui.KeyUp, func() { w.nextHunk(-1) })
		ui.Shortcut(0, ui.KeyEscape, func() {
			if w.findingV.Peek() {
				return
			}
			if w.selHunk >= 0 {
				w.setSelHunk(-1, -1)
				w.publishRows()
			}
		})
		ui.Shortcut(ui.Alt, ui.KeyZ, toggleWrap)
		ui.Shortcut(ui.Shift, ui.KeySlash, func() { w.setHelp(true) })
	})
}

// syncCurrentFromScroll makes the file at the top of the surface the
// current one, and chooses it in the tree.
func (w *window) syncCurrentFromScroll() {
	if w.diffListEl == nil {
		return
	}
	if time.Since(w.revealedAt) < 1200*time.Millisecond {
		// The surface just went to a file, and is still on its way.
		return
	}
	first, last := w.diffListEl.Visible()
	if last < first {
		return
	}
	for i := max(first, 0); i < len(w.rows) && i <= last; i++ {
		r := w.rows[i]
		if r.kind == rowCommit || r.kind == rowGroup || int(r.file) >= len(w.files) {
			continue
		}
		file := int(r.file)
		if file != w.current {
			w.setCurrent(file)
			w.selectTreeFile(file)
		}
		return
	}
}

// surfaceScroll scrolls the file under the pointer sideways with the wheel
// or trackpad, as the rows used to do each for itself: one input handler on
// the surface leaves the lines' text selectable.
func (w *window) surfaceScroll(ev ui.ScrollEvent) bool {
	if math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
		return false
	}
	// The file under the pointer, or the one at the top of the surface as
	// the pointer settles there.
	f := w.hoverFile
	if f == nil && w.current >= 0 && w.current < len(w.files) {
		f = w.files[w.current]
	}
	if f == nil || w.diffListEl == nil {
		return false
	}
	c := ui.Current()
	b := w.diffListEl.Bounds()
	gutter := w.gutterWidth(c, f)
	code := b.W - 2*gutter - 40
	if w.splitFile(f) {
		code = b.W/2 - gutter - 30
	}
	limit := max(float32(f.metrics().maxCols)*w.charWidth(c)-code, 0)
	hs := w.hscrollAt(f.Path)
	hs.Set(min(max(hs.Peek()+ev.DX, 0), limit))
	return true
}

// revealFile scrolls the surface to a file's card.
func (w *window) revealFile(i int) {
	for r := range w.rows {
		if w.rows[r].kind == rowHeader && int(w.rows[r].file) == i {
			w.scrollDiffTo(r, s.Start)
			break
		}
	}
	w.setCurrent(i)
	w.revealedAt = time.Now()
}

func (w *window) diffRow(c *ui.Context, r row) {
	switch r.kind {
	case rowCommit:
		if cm := w.commit; cm != nil {
			w.commitMessage(c, cm).Style(s.Margin(12, 0, 0))
		}
		return
	case rowGroup:
		w.groupRow(c, int(r.gap))
		return
	}
	if int(r.file) >= len(w.files) {
		return
	}
	f := w.files[r.file]
	switch r.kind {
	case rowHeader:
		w.fileHeader(c, int(r.file), f)
	case rowNote:
		w.card().Style(s.Padding(10, 16), s.Background(pal.gapBg)).Children(func() {
			ui.Text(w.fileNote(f)).Style(s.FontSize(uiSize(13)), s.TextColor(pal.gapText))
		})
	case rowGap:
		w.gapRow(c, f, r)
	case rowImage:
		w.imageRow(c, f)
	case rowLine:
		w.lineRow(c, f, r)
	case rowEnd:
		if f.collapsed && !w.forceOpen(int(r.file)) {
			ui.Box().Style(s.Height(0))
			return
		}
		ui.Box().Style(s.Height(4), s.Background(pal.codeBg), s.BorderWidth(0, 1, 1, 1), s.BorderColor(pal.cardBorder),
			s.Radius(0, 0, cardRadius, cardRadius))
	}
}

// card is a row inside a file's card, between its sides.
func (w *window) card() ui.Element {
	return ui.Row().Style(s.Background(pal.codeBg), s.BorderWidth(0, 1, 0, 1), s.BorderColor(pal.cardBorder))
}

// forceOpen reports whether a collapsed file shows its lines anyway, as
// the files holding matches of the find bar do.
func (w *window) forceOpen(i int) bool {
	return w.searching() && w.fileMatches[i]
}

func (w *window) fileHeader(c *ui.Context, idx int, f *fileState) {
	collapsed := f.collapsed && !w.forceOpen(idx)
	viewed := w.isViewed(f)
	// The band above the header spaces the cards, and hides the lines
	// scrolling under it while it is pinned.
	ui.Column().Style(s.Padding(12, 0, 0, 0), s.Background(pal.appBg)).Children(func() {
		h := ui.Row().Style(s.Height(46), s.Padding(0, 8, 0, 6), s.Gap(8), s.Background(pal.headerBg),
			s.BorderWidth(1), s.Dynamic(func() s.Attr {
				if idx == w.currentV.Get() && w.diffListEl != nil && w.diffListEl.FocusWithin() {
					return s.BorderColor(s.Palette.Accent.Alpha(0.6))
				}
				return s.BorderColor(pal.cardBorder)
			})).Group()
		if collapsed {
			h.Style(s.Radius(cardRadius))
		} else {
			h.Style(s.Radius(cardRadius, cardRadius, 0, 0))
		}
		abs, absErr := w.repo.AbsPath(f.Path)
		h.ContextMenu(func(m *ui.Menu) {
			m.Item(locales.OpenInEditor()).Disabled(f.Status == diff.Deleted).OnClick(func() {
				w.openInEditor(f.Path, firstLine(f))
			})
			m.Item(fileManagerLabel()).Disabled(absErr != nil || f.Status == diff.Deleted).OnClick(func() {
				revealInFileManager(abs)
			})
			m.Item(locales.CopyPath()).OnClick(func() { c.WriteClipboard(f.Path) })
			m.Item(locales.ViewedLabel()).Checked(viewed).OnClick(func() { w.setViewed(f, !viewed) })
			m.Separator()
			m.Item(locales.DiffCollapseAll()).OnClick(func() { w.setAllCollapsed(true) })
			m.Item(locales.DiffExpandAll()).OnClick(func() { w.setAllCollapsed(false) })
		})
		h.Children(func() {
			toggle := ui.ButtonBase().Style(s.Gap(8), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(46), s.Cursor(s.CursorPointer), s.Hover(s.Background(colChip))).Label(f.Path).FocusRing(false)
			toggle.Tooltip(f.Path)
			toggle.OnClick(func() {
				f.collapsed = !collapsed
				if !f.collapsed && w.searching() {
					w.fileMatches[idx] = true
				}
				w.publishRows()
			})
			toggle.Children(func() {
				chevron := ui.Box().Style(s.Width(26), s.Height(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
				chevron.Children(func() {
					ic := ui.Icon(iconChevronDown).Style(s.FontSize(uiSize(15)), s.TextColor(s.Palette.TextMuted),
						s.Rotate(func() float32 {
							if collapsed {
								return -90
							}
							return 0
						}))
					_ = ic
				})
				icon, color := fileIconSVG(f)
				ui.Icon(icon).Style(s.FontSize(uiSize(15)), s.TextColor(color))
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					pathColor := s.Palette.Text
					if collapsed || viewed {
						pathColor = s.Palette.TextMuted
					}
					ui.RichText(func() {
						ui.Text(f.Dir()).Style(s.TextColor(s.Palette.TextMuted))
						ui.Text(f.Name()).Style(s.TextColor(pathColor))
					}).Style(s.Font(w.codeFont()), s.FontSize(uiSize(14)), s.SingleLine(true))
					if f.OldPath != f.Path {
						ui.Text(locales.RenamedFrom(f.OldPath)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)),
							s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
			})
			// The copy button shows while the pointer is over the header; it
			// is always built, so that the elements after it keep their state.
			cp := iconButton(iconCopy, locales.CopyPathTip()).Style(s.Opacity(0),
				s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
			cp.OnClick(func() {
				c.WriteClipboard(f.Path)
				c.Toast(locales.CopiedFile(f.Name()))
			})
			open := iconButton(iconOpen, locales.OpenInEditorTip()).Disabled(f.Status == diff.Deleted || f.Directory || f.Submodule)
			if f.Status == diff.Deleted {
				open.Tooltip(locales.DeletedCannotOpen())
			}
			open.OnClick(func() { w.openInEditor(f.Path, firstLine(f)) })
			if countable(f) && (f.Additions > 0 || f.Deletions > 0) {
				ui.Row().Style(s.Gap(8), s.Padding(4, 9), s.Radius(14), s.Background(pal.pill), s.NoShrink(true)).
					Tooltip(locales.AddedLines(f.Additions) + ", " + locales.RemovedLines(f.Deletions)).Children(func() {
					ui.Text("+"+thousands(f.Additions)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.TextColor(pal.addText))
					ui.Text("-"+thousands(f.Deletions)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.TextColor(pal.delText))
				})
			}
			if f.Submodule {
				submoduleTag(false)
			}
			if f.Generated {
				ui.Text(locales.GeneratedLabel()).Style(s.FontSize(uiSize(12)), s.Padding(4, 9), s.Radius(14),
					s.Background(pal.ref.Alpha(0.15)), s.TextColor(pal.ref), s.NoShrink(true))
			}
			w.viewedButton(c, f, viewed)
		})
	})
}

// viewedButton marks a file viewed, which collapses it.
func (w *window) viewedButton(c *ui.Context, f *fileState, viewed bool) {
	on := ui.NewSignal(viewed)
	b := ui.CheckboxBase(on).Style(s.Gap(7), s.Height(30), s.Padding(0, 11), s.Radius(14), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(colBorderSoft), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.hover)), s.Checked(s.BorderColor(pal.viewed.Alpha(0.44)), s.TextColor(pal.viewed))).Label(locales.ViewedLabel())
	b.OnClick(func() {
		w.setViewed(f, !viewed)
	})
	b.Children(func() {
		box := ui.Box().Style(s.Width(15), s.Height(15), s.Radius(4), s.Align(s.Center), s.Justify(s.Center))
		if viewed {
			box.Style(s.Background(pal.viewed)).Children(func() {
				ui.Icon(iconCheck).Style(s.FontSize(uiSize(12)), s.TextColor(pal.codeBg))
			})
		} else {
			box.Style(s.BorderWidth(1.5), s.BorderColor(colBorder))
		}
		color := s.Palette.Text
		if viewed {
			color = pal.viewed
		}
		ui.Text(locales.ViewedLabel()).Style(s.FontSize(uiSize(13)), s.TextColor(color))
	})
}

// setAllCollapsed collapses or expands every file.
func (w *window) setAllCollapsed(collapsed bool) {
	for _, f := range w.files {
		f.collapsed = collapsed
	}
	w.publishRows()
	w.publishTree()
}

// firstLine is the first changed line of a file, to open it there.
func firstLine(f *fileState) int {
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			if l.Kind == diff.Add {
				return l.New
			}
		}
		if h.NewStart > 0 {
			return h.NewStart
		}
	}
	return 0
}

// gutterWidth is the width of a column of line numbers.
func (w *window) gutterWidth(c *ui.Context, f *fileState) float32 {
	return float32(f.metrics().digits)*w.charWidth(c) + 18
}

func (w *window) gapRow(c *ui.Context, f *fileState, r row) {
	gutter := w.gutterWidth(c, f)
	if !w.splitFile(f) && !f.oneSided() {
		gutter = 2*gutter - 4
	}
	first, last := r.gap == 0, int(r.gap) == len(f.Hunks)
	n := int(r.count)
	expand := func(top, bottom int) {
		if f.expanded == nil {
			f.expanded = map[int]gapShown{}
		}
		sh := f.expanded[int(r.gap)]
		sh.top += top
		sh.bottom += bottom
		f.expanded[int(r.gap)] = sh
		f.metricsDone = false
		w.publishRows()
	}
	all := func() { expand(n, 0) }
	can := f.canExpand()
	w.card().Style(s.Height(30), s.Background(pal.gapBg)).Children(func() {
		ui.Row().Style(s.Width(gutter+4), s.Height(30), s.NoShrink(true)).Children(func() {
			button := func(svg *ui.SVG, tip string, action func()) {
				b := ui.ButtonBase().Style(s.Grow(1), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.TextColor(pal.gapText), s.Cursor(s.CursorPointer), s.BorderWidth(0, 2, 0, 0), s.BorderColor(pal.codeBg), s.Hover(s.TextColor(s.Palette.Text), s.Background(pal.hover))).Label(tip).Disabled(!can)
				b.Tooltip(tip)
				b.OnClick(action)
				b.Children(func() { ui.Icon(svg).Style(s.FontSize(uiSize(14))) })
			}
			switch {
			case n <= expandStep && first:
				button(iconArrowUp, locales.ShowLinesAbove(), all)
			case n <= expandStep && last:
				button(iconArrowDown, locales.ShowLinesBelow(), all)
			case n <= expandStep:
				button(iconExpand, locales.ShowLines(), all)
			default:
				if !first {
					button(iconArrowDown, locales.ShowMoreLines(fmt.Sprint(expandStep)), func() { expand(expandStep, 0) })
				}
				if !last {
					button(iconArrowUp, locales.ShowMoreLines(fmt.Sprint(expandStep)), func() { expand(0, expandStep) })
				}
			}
		})
		label := ui.ButtonBase().Style(s.Padding(0, 12), s.Height(30), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true))).FocusRing(false).Disabled(!can)
		label.OnClick(func() {
			switch {
			case n <= expandStep:
				all()
			case first:
				expand(0, expandStep)
			case last:
				expand(expandStep, 0)
			default:
				expand(expandStep, expandStep)
			}
		})
		label.Children(func() {
			ui.Text(locales.UnmodifiedLine(n)).Style(s.FontSize(uiSize(13)), s.TextColor(pal.gapText))
		})
		if n > expandStep {
			b := ui.ButtonBase().Style(s.Padding(3, 8), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.hover))).Disabled(!can)
			b.OnClick(all)
			b.Children(func() {
				ui.Text(locales.ExpandAllLabel()).Style(s.FontSize(uiSize(13)), s.TextColor(pal.gapText))
			})
		}
		if h := r.gap; int(h) < len(f.Hunks) && f.Hunks[h].Section != "" {
			ui.Text(f.Hunks[h].Section).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.TextColor(pal.gapText),
				s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		}
	})
}

// lineSide is what one side of a line row shows.
type lineSide struct {
	present bool
	kind    diff.LineKind
	num     int
	text    string
	segs    []highlight.Seg
	words   []diff.Range
	hunk    int32
	index   int32 // the line's index in its hunk, -1 for expanded context
}

// sideOf returns a line of a row for the old or the new side.
func (w *window) sideOf(f *fileState, r row, sd side) lineSide {
	if r.hunk < 0 {
		// Expanded context.
		ls := lineSide{present: true, kind: diff.Context, hunk: -1, index: -1}
		if sd == sideOld {
			ls.num = int(r.old)
			ls.text = f.contextText(r.old, r.new)
			if int(r.old) <= len(f.oldHL) {
				ls.segs = f.oldHL[r.old-1]
			} else if int(r.new) <= len(f.newHL) {
				ls.segs = f.newHL[r.new-1]
			}
		} else {
			ls.num = int(r.new)
			ls.text = f.contextText(r.old, r.new)
			if int(r.new) <= len(f.newHL) {
				ls.segs = f.newHL[r.new-1]
			}
		}
		return ls
	}
	idx := r.a
	if sd == sideNew && w.splitFile(f) {
		idx = r.b
	}
	l := f.lineAt(r.hunk, idx)
	if l == nil {
		return lineSide{}
	}
	ls := lineSide{present: true, kind: l.Kind, text: l.Text, hunk: r.hunk, index: idx}
	if l.Kind == diff.Del {
		ls.num = l.Old
		if l.Old <= len(f.oldHL) {
			ls.segs = f.oldHL[l.Old-1]
		}
	} else {
		ls.num = l.New
		if sd == sideOld && l.Kind == diff.Context {
			ls.num = l.Old
		}
		if l.New > 0 && l.New <= len(f.newHL) {
			ls.segs = f.newHL[l.New-1]
		}
	}
	ls.words = f.words[[2]int{int(r.hunk), int(idx)}]
	return ls
}

func (w *window) lineRow(c *ui.Context, f *fileState, r row) {
	gutter := w.gutterWidth(c, f)
	lh := w.lineHeight()
	e := w.card().Style(s.Align(s.Stretch), s.MinHeight(lh))
	if !w.splitFile(f) {
		ls := w.sideOf(f, r, sideNew)
		sd := sideNew
		if ls.kind == diff.Del {
			sd = sideOld
		}
		e.Children(func() {
			w.lineCell(c, f, r, ls, sd, gutter, !f.oneSided())
		})
		return
	}
	e.Children(func() {
		left := w.sideOf(f, r, sideOld)
		right := w.sideOf(f, r, sideNew)
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
			w.lineCell(c, f, r, left, sideOld, gutter, false)
		})
		ui.Box().Style(s.Width(1), s.NoShrink(true), s.Background(pal.cardBorder))
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
			w.lineCell(c, f, r, right, sideNew, gutter, false)
		})
	})
}

// lineCell shows a line: its numbers and its code.
func (w *window) lineCell(c *ui.Context, f *fileState, r row, ls lineSide, sd side, gutter float32, unified bool) {
	lh := w.lineHeight()
	if !ls.present {
		ui.Box().Style(s.Grow(1), s.Background(pal.emptySide), s.MinHeight(lh))
		return
	}
	bg, gutterBg, bar, numColor := pal.codeBg, pal.codeBg, s.Transparent, pal.lineNumber
	var wordColor s.Color
	switch ls.kind {
	case diff.Add:
		bg, gutterBg, bar, numColor, wordColor = pal.addBg, pal.addGutter, pal.addBar, pal.addBar, pal.addWord
	case diff.Del:
		bg, gutterBg, bar, numColor, wordColor = pal.delBg, pal.delGutter, pal.delBar, pal.delBar, pal.delWord
	}
	selected := w.isSelectedLine(f, ls)
	if selected {
		bg = blend(bg, pal.selected)
		gutterBg = blend(gutterBg, pal.selected)
	}
	cell := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Stretch), s.Background(bg),
		s.Hover(s.Background(blend(bg, pal.hover.Alpha(0.5)))))
	cell.OnHover(func(in bool) {
		if in {
			w.hoverFile = f
		} else if w.hoverFile == f {
			w.hoverFile = nil
		}
	})
	cell.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.CopyLine()).OnClick(func() { c.WriteClipboard(ls.text) })
		m.Separator()
		line := ls.num
		if sd == sideOld {
			line = 0
		}
		m.Item(locales.OpenInEditor()).Disabled(f.Status == diff.Deleted).OnClick(func() {
			w.openInEditor(f.Path, line)
		})
		abs, err := w.repo.AbsPath(f.Path)
		m.Item(fileManagerLabel()).Disabled(err != nil || f.Status == diff.Deleted).OnClick(func() {
			revealInFileManager(abs)
		})
		m.Item(locales.CopyPathWithLine()).OnClick(func() {
			c.WriteClipboard(fmt.Sprintf("%s:%d", f.Path, ls.num))
		})
	})
	cell.Children(func() {
		num := func(n int, width float32) {
			txt := ""
			if n > 0 {
				txt = fmt.Sprint(n)
			}
			ui.Text(txt).Style(s.Font(w.codeFont()), s.FontSize(w.codeSize()-1), s.FixedLineHeight(lh), s.TextColor(numColor), s.Width(width), s.TextAlign(s.End), s.Padding(0, 8, 0, 0), s.NoShrink(true)).Unselectable()
		}
		ui.Row().Style(s.NoShrink(true), s.Align(s.Start), s.Background(gutterBg),
			s.Hover(s.Background(blend(gutterBg, pal.hover.Alpha(0.5))))).Children(func() {
			ui.Box().Style(s.Width(4), s.AlignSelf(s.Stretch), s.Background(bar))
			if unified {
				old, new := 0, 0
				if r.hunk < 0 {
					old, new = int(r.old), int(r.new)
				} else if l := f.lineAt(r.hunk, ls.index); l != nil {
					old, new = l.Old, l.New
				}
				num(old, gutter-4)
				num(new, gutter-4)
			} else {
				num(ls.num, gutter-4)
			}
		})
		spans := w.lineSpans(f, ls, sd, wordColor)
		hs := w.hscrollAt(f.Path)
		// The margin keeps the clipped code clear of the line numbers.
		code := ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Overflow(s.ClipX), s.Margin(0, 10))
		code.Children(func() {
			style := s.Of(s.Font(w.codeFont()), s.FontSize(w.codeSize()), s.FixedLineHeight(lh),
				s.TextColor(pal.code), s.Cursor(s.CursorText))
			if !w.settings.WordWrap {
				style = s.Of(style, s.NoWrap(true), s.AlignSelf(s.Start), s.Position(s.Relative),
					s.Left(func() float32 { return -hs.Get() }))
			}
			ui.Spans(spans).Style(style)
		})
	})
}

// lineSpans styles the code of a line: kept from publish to publish, apart
// from the lines holding matches of the find bar, whose marks move.
func (w *window) lineSpans(f *fileState, ls lineSide, sd side, wordColor s.Color) []ui.Span {
	var marks []mark
	for _, rg := range ls.words {
		marks = append(marks, mark{Range: rg, color: wordColor})
	}
	if w.searching() {
		if found := findRanges(ls.text, w.query); found != nil {
			active := w.activeMatch(f, ls)
			for _, rg := range found {
				color := pal.match
				if active {
					color = pal.matchNow
				}
				marks = append(marks, mark{Range: rg, color: color})
			}
			return codeSpans(ls.text, ls.segs, marks)
		}
	}
	key := spanKey{hunk: ls.hunk, index: ls.index, num: int32(ls.num), side: sd}
	if spans, ok := f.spans[key]; ok {
		return spans
	}
	spans := codeSpans(ls.text, ls.segs, marks)
	if f.spans == nil {
		f.spans = map[spanKey][]ui.Span{}
	}
	f.spans[key] = spans
	return spans
}

// blend lays a translucent color over another.
func blend(base, over s.Color) s.Color { return over.Over(base) }

// imageRow shows a changed picture: the old one and the new one, side by
// side, on a checkerboard for their transparency.
func (w *window) imageRow(c *ui.Context, f *fileState) {
	pane := func(label, missing string, img *ui.Bitmap, size int, bar s.Color) {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(14), s.Gap(8), s.Align(s.Center)).Children(func() {
			if img == nil {
				ui.Text(missing).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
				return
			}
			iw, ih := img.Size()
			scale := min(float32(1), 320/float32(max(ih, 1)))
			ui.Box().Style(s.Width(float32(iw)*scale), s.Height(float32(ih)*scale), s.MaxWidth(s.Percent(100)), s.Radius(4),
				s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Overflow(s.Clip),
				ui.GradientFill(ui.Stripes{Color: colChecker, Width: 6, Gap: 6, Angle: 45})).Children(func() {
				ui.Image(img).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(bar))
				ui.Textf("%s · %d×%d · %s", label, iw, ih, formatBytes(size)).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted))
			})
		})
	}
	w.card().Style(s.Align(s.Stretch)).Children(func() {
		if f.Status != diff.Added && f.Status != diff.Untracked {
			pane(locales.OldImage(), locales.NoOldImage(), f.oldImage, f.oldSize, pal.delBar)
		}
		if f.Status != diff.Deleted && f.Status != diff.Added && f.Status != diff.Untracked {
			ui.Box().Style(s.Width(1), s.Background(pal.cardBorder))
		}
		if f.Status != diff.Deleted {
			pane(locales.NewImage(), locales.NoNewImage(), f.newImage, f.newSize, pal.addBar)
		}
	})
}

// formatBytes writes a size: 512 B, 1.5 KiB, 12 MiB.
func formatBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v, unit := float64(n)/1024, "KiB"
	for _, u := range []string{"MiB", "GiB"} {
		if v < 1024 {
			break
		}
		v, unit = v/1024, u
	}
	if v < 10 {
		return fmt.Sprintf("%.1f %s", v, unit)
	}
	return fmt.Sprintf("%.0f %s", v, unit)
}
