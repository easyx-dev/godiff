package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo/ui"
)

func (w *window) view(c *ui.Context) {
	applyUIType(c)
	if debugFrames {
		start := time.Now()
		defer func() {
			d := time.Since(start)
			if since := start.Sub(w.switchedAt); since < 3*time.Second {
				log.Printf("frame %v after the switch: view %v (files %d, rows %d, loading %v)", since, d, len(w.files), len(w.rows), w.loading)
			} else if d > 4*time.Millisecond {
				log.Printf("slow view: %v (rows %d)", d, len(w.rows))
			}
		}()
	}
	t := c.Theme()
	pal := paletteFor(t)
	w.now = c.Now()
	if w.regroupPending {
		w.regroupPending = false
		w.regroup()
	}
	// The find bar's matches are found before the toolbar builds, which
	// shows how many there are.
	if len(w.files) > 0 && w.loadErr == nil && w.query != w.matchesFor && (w.finding || w.matchesFor != "") {
		w.updateMatches()
	}
	// On macOS, the window shows the sidebar's material where nothing is
	// drawn. Elsewhere it would show black, as under the translucent edge
	// of the sidebar, so the sidebar's color is drawn there instead. The
	// root's tracking reaches every text of the interface.
	c.Root().Background(w.sidebarBg(t)).LetterSpacing(textSpacing)

	reviewBuilt := false
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		right := w.settings.SidebarPosition == "right"
		if w.sidebarShown && !right {
			w.sidebar(c)
			w.sidebarResizer(c, pal)
		}
		ui.Column(c).Grow(1).MinWidth(0).Background(pal.appBg).Children(func() {
			w.toolbar(c, pal)
			reviewBuilt = w.mainArea(c, pal)
		})
		if w.sidebarShown && right {
			w.sidebarResizer(c, pal)
			w.sidebar(c)
		}
	})
	w.shortcuts(c, reviewBuilt)
	w.palette(c)
	w.sourceDialog(c)
	w.shortcutsHelp(c)
	w.settingsPage(c)
	if !w.focusedOnce && reviewBuilt {
		// The review takes the keys as the window opens.
		w.focusedOnce = true
		w.focusList = true
	}
	if w.focusList && w.list.Focus(c) {
		w.focusList = false
	}
}

// debugFrames logs the views that take long to build.
var debugFrames = os.Getenv("GODIFF_DEBUG") != ""

// tabBarShown reports whether the frame draws the tab bar above the review.
func (w *window) tabBarShown() bool {
	return w.frame != nil && w.frame.tabBarNeeded()
}

// toolbar is the bar along the top of the review, which drags the window.
func (w *window) toolbar(c *ui.Context, pal *palette) {
	t := c.Theme()
	// The traffic lights sit along the top, in the sidebar where it is on
	// the left, or else in this bar.
	bar := c.TitleBar()
	sidebarRight := w.sidebarShown && w.settings.SidebarPosition == "right"
	left := float32(14)
	if !w.sidebarShown || sidebarRight {
		left = bar.Left + 8
	}
	right := float32(12)
	if !sidebarRight {
		right += bar.Right
	}
	ui.Row(c).Height(titleBarHeight(c)).AlignItems(ui.Center).Padding(0, right, 0, left).Gap(8).Shrink(0).DragWindow().
		BorderWidth(0, 0, 1, 0).BorderColor(pal.cardBorder).Background(pal.headerBg.Alpha(0.6)).Children(func() {
		if !w.sidebarShown {
			w.sidebarToggle(c)
		}
		if w.tabBarShown() {
			// The projects' tabs take the place of the repository's name,
			// each with the branch it reviews.
			w.frame.tabs(c)
		} else {
			// The repository: its name, where it is, and its branch.
			ui.Column(c).Gap(1).Shrink(1).MinWidth(0).Tooltip(w.repo.Root).Children(func() {
				ui.Text(c, filepath.Base(w.repo.Root)).FontSize(uiSize(14)).SingleLine()
				ui.Text(c, filepath.Dir(abbreviateHome(w.repo.Root))).FontSize(uiSize(12)).TextColor(t.TextMuted).SingleLine()
			})
			if w.branch != "" {
				chip(c, pal, iconBranch, w.branch, t.TextMuted).Tooltip(locales.BranchTooltip(w.branch))
			}
		}
		switch w.source.kind {
		case sourceCommit:
			label := shortHash(w.source.ref)
			chip(c, pal, iconCommit, label, pal.ref).Font(w.codeFont()).Tooltip(w.source.ref)
		case sourceBranch:
			chip(c, pal, iconBranch, locales.BranchCompare(w.source.ref), pal.ref)
		}
		if w.loading && len(w.files) > 0 {
			ui.Spinner(c).Label(locales.Loading()).Size(14, 14)
		}
		ui.Spacer(c)
		if !w.commitOpen {
			// The find field takes the place of its button, the refresh,
			// the grouping and the layout. The Files tab reads one file
			// rather than the diffs, so only the refresh is its own.
			if w.tab != 2 {
				if w.finding {
					w.findField(c)
				} else if iconButton(c, iconSearch, locales.FindInDiffsTip()).Clicked() {
					w.finding = true
				}
			}
			if iconButton(c, iconRefresh, locales.RefreshChangesTip()).Clicked() {
				w.refresh()
			}
			if w.tab != 2 {
				w.groupControl(c, pal)
				w.layoutControl(c, pal)
			}
		}
	})
}

// findField is the find in the diffs, in the toolbar: a field, how many
// matches there are, and the buttons moving between them. It takes the
// focus as it opens.
func (w *window) findField(c *ui.Context) {
	t := c.Theme()
	// It shrinks before the controls beside it are pushed out of the
	// window, as the sidebar leaves little of a narrow one.
	box := ui.Row(c).Height(28).Width(268).Shrink(1).MinWidth(120).Padding(0, 5, 0, 8).Gap(5).Radius(7).Background(colField)
	// The field's state goes as it closes, opening anew with the focus.
	opening := ui.Local(box, "find-opened", func() bool { return true })
	box.Children(func() {
		ui.Icon(c, iconSearch).FontSize(uiSize(14)).TextColor(t.TextMuted)
		in := ui.TextInputBase(c, &w.query).Placeholder(locales.FindInDiffs()).Label(locales.FindInDiffs()).
			FontSize(13).Grow(1).MinWidth(0)
		if *opening {
			*opening = false
			in.Focus()
		}
		if in.Focused() {
			box.Shadow(0, 0, 0, 3, t.Focus.Alpha(0.45))
			w.typing = true
		}
		if in.Changed() {
			// A new query starts at its first match.
			w.match = 0
			w.showMatch()
		}
		if in.Submitted() {
			w.stepMatch(1)
		}
		if q := strings.TrimSpace(w.query); q != "" {
			label := locales.FindNoMatches()
			if len(w.matches) > 0 {
				label = fmt.Sprintf("%d/%d", w.match+1, len(w.matches))
			}
			ui.Text(c, label).Font(w.codeFont()).FontSize(uiSize(12)).TextColor(t.TextMuted).Shrink(0)
		}
		nav := func(svg *ui.SVG, tip string, d int) {
			b := ui.ButtonBase(c).Size(22, 22).Radius(5).Center().Label(tip).Tooltip(tip).TextColor(t.TextMuted)
			if len(w.matches) > 0 {
				b.Cursor(ui.CursorPointer)
			} else {
				b.Disabled(true)
			}
			if b.Hovered() && len(w.matches) > 0 {
				b.Background(colHoverSoft)
			}
			b.Children(func() { ui.Icon(c, svg).FontSize(uiSize(13)) })
			if b.Clicked() {
				w.stepMatch(d)
			}
		}
		nav(iconArrowUp, locales.FindPreviousTip(), -1)
		nav(iconArrowDown, locales.FindNextTip(), 1)
		if iconButton(c, iconClose, locales.FindCloseTip()).Size(22, 22).Clicked() {
			w.closeFind()
		}
	})
}

// stepMatch moves the current match by d, round the ends, and shows it.
func (w *window) stepMatch(d int) {
	if len(w.matches) == 0 {
		return
	}
	w.match = (w.match + d + len(w.matches)) % len(w.matches)
	w.showMatch()
}

// closeFind closes the find bar, and shows every file again.
func (w *window) closeFind() {
	w.finding = false
	w.query, w.match = "", 0
	w.rowsDirty = true
}

// chip is a label in a pill, as the branch.
func chip(c *ui.Context, pal *palette, svg *ui.SVG, label string, color ui.Color) ui.Element {
	return ui.Row(c).Gap(5).Padding(3, 8).Radius(12).Background(colChip).
		Border(1, colChipBorder).TextColor(color).Shrink(1).MinWidth(0).MaxWidth(240).Children(func() {
		ui.Icon(c, svg).FontSize(uiSize(13))
		ui.Text(c, label).FontSize(uiSize(13)).SingleLine()
	})
}

// layoutControl switches between split and unified diffs.
func (w *window) layoutControl(c *ui.Context, pal *palette) {
	t := c.Theme()
	choice := 0
	if !w.split() {
		choice = 1
	}
	seg := ui.SegmentedBase(c, &choice, 2)
	seg.Track.Padding(2).Gap(2).Radius(8).Background(colTrack).Label(locales.SettingsDiffLayout()).Children(func() {
		for i, it := range []struct {
			icon *ui.SVG
			name string
		}{{iconSplit, locales.DiffSplit()}, {iconUnified, locales.DiffUnified()}} {
			s := seg.Segment(i).Size(30, 24).Radius(6).Center().Label(it.name).Tooltip(it.name).TextColor(t.TextMuted).Cursor(ui.CursorPointer)
			if i == choice {
				s.Background(pal.headerBg).Shadow(0, 1, 2, 0, colShadowSoft).TextColor(t.Text)
			}
			s.OnClick(func() {
				split := i == 0
				if split != w.split() {
					toggleLayout()
					w.settings.DiffStyle = map[bool]string{true: "split", false: "unified"}[split]
					w.rowsDirty = true
				}
			})
			s.Children(func() { ui.Icon(c, it.icon).FontSize(uiSize(15)) })
		}
	})

}

// mainArea shows the review, the commit view, the file the Files tab
// chose, or why there is nothing, and reports whether it built the review
// list in this pass.
func (w *window) mainArea(c *ui.Context, pal *palette) bool {
	if w.tab == 2 {
		w.filesView(c, pal)
		return false
	}
	if w.commitOpen && w.source.kind == sourceWorkingTree {
		w.commitView(c)
		return false
	}
	if len(w.files) > 0 && w.loadErr == nil {
		w.scopeBar(c, pal)
	}
	// The find field lives in the toolbar; here only its effect on the
	// rows is kept: every file shows again once it closes.
	if !w.finding && w.matchesFor != "" {
		w.query = ""
		w.rowsDirty = true
	}

	// A load shows locales.Thinking() once it takes long: until then the window
	// keeps what it showed, so that quick loads change it once.
	waiting := w.loading && len(w.files) == 0
	slow := false
	if waiting {
		if left := thinkingDelay - time.Since(w.loadStart); left > 0 {
			c.After(left)
		} else {
			slow = true
		}
	}
	// The commit's message shows at once, from the history, until it
	// shows atop the changes.
	if w.source.kind == sourceCommit && w.commit != nil && w.loadErr == nil && len(w.files) == 0 {
		w.commitMessage(c, pal).Margin(11, 12, 0)
	}
	switch {
	case w.loadErr != nil:
		emptyPanel(c, pal, locales.ErrUnableToRead(), errorText(w.loadErr), nil)
	case slow:
		thinking(c)
	case waiting && len(w.files) == 0:
		ui.Box(c).Grow(1)
	case len(w.files) == 0:
		title, detail := locales.NoLocalChanges(), abbreviateHome(w.repo.Root)
		switch w.source.kind {
		case sourceCommit:
			title, detail = locales.NoChangesInCommit(), shortHash(w.source.ref)
		case sourceBranch:
			title, detail = locales.NoChanges(), w.source.ref
		}
		emptyPanel(c, pal, title, detail, func() {
			if w.source.kind == sourceWorkingTree && len(w.history) > 0 {
				if ui.Button(c, locales.CmdShowHistory()).Clicked() {
					w.tab, w.sidebarShown = 1, true
				}
			}
		})
	default:
		if w.rowsDirty {
			w.updateMatches()
			w.buildRows()
		}
		if len(w.rows) == 0 {
			// Nothing shows: no place to return to.
			w.place = nil
			title, detail := locales.NoMatchingFiles(), strings.TrimSpace(w.filter)
			if w.searching() {
				title, detail = locales.NoMatchesInDiffs(), strings.TrimSpace(w.query)
			}
			if detail == "" {
				detail = locales.WhitespaceHidden()
			}
			emptyPanel(c, pal, title, detail, nil)
			return false
		}
		w.diffList(c)
		return true
	}
	return false
}

// commitMessage shows the message of the commit reviewed.
func (w *window) commitMessage(c *ui.Context, pal *palette) ui.Element {
	t := c.Theme()
	cm := w.commit
	return ui.Column(c).Padding(12, 16).Gap(6).Radius(cardRadius).Background(pal.headerBg).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Avatar(c, cm.Author, nil).Size(26, 26)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, cm.Subject).FontSize(uiSize(14)).SingleLine().Selectable().Cursor(ui.CursorText)
				ui.Text(c, locales.CommittedBy(cm.Author, relativeTime(w.now, cm.Time))).FontSize(uiSize(12)).TextColor(t.TextMuted).
					Tooltip(cm.Email + " · " + cm.Time.Format("Mon Jan 2 15:04:05 2006"))
			})
			ui.Text(c, shortHash(cm.Hash)).Font(w.codeFont()).FontSize(uiSize(13)).TextColor(pal.ref).Selectable().Cursor(ui.CursorText)
		})
		if cm.Body != "" {
			ui.Text(c, cm.Body).FontSize(uiSize(14)).Selectable().Cursor(ui.CursorText).Padding(4, 0, 0, 36).TextColor(t.Text.Alpha(0.85))
		}
	})
}

// emptyPanel says why there is nothing to show.
func emptyPanel(c *ui.Context, pal *palette, title, detail string, actions func()) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
		ui.Column(c).MaxWidth(520).Padding(28).Gap(10).Radius(16).Background(pal.headerBg).Border(1, pal.cardBorder).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconFileDiff).FontSize(uiSize(28)).TextColor(t.TextMuted)
			ui.Text(c, title).FontSize(uiSize(15)).TextAlign(ui.Center)
			if detail != "" {
				ui.Text(c, detail).FontSize(uiSize(14)).Font(defaultCodeFont).TextColor(t.TextMuted).TextAlign(ui.Center).Selectable().Cursor(ui.CursorText)
			}
			if actions != nil {
				ui.Row(c).Gap(8).Margin(6, 0, 0).Children(actions)
			}
		})
	})
}

// thinkingDelay is how long a load goes before the window says so.
const thinkingDelay = 200 * time.Millisecond

// thinking shows that the changes are loading.
func thinking(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Children(func() {
		label := ui.Text(c, locales.Thinking()).Italic().FontSize(uiSize(14)).Font(defaultCodeFont).TextColor(t.TextMuted)
		label.Opacity(0.5 + 0.5*label.Loop("pulse", 1600*time.Millisecond, ui.Bounce(ui.EaseInOut)))
	})
}

// shortcuts handles the window's keys that the menus do not.
func (w *window) shortcuts(c *ui.Context, reviewBuilt bool) {
	if w.frame != nil {
		if c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab) {
			w.frame.cycleTab(-1)
		}
		if c.Shortcut(ui.Ctrl, ui.KeyTab) {
			w.frame.cycleTab(1)
		}
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyP) {
		w.paletteOpen = !w.paletteOpen
		w.paletteRow = 0
	}
	// Escape closes the find field, which holds the keys while it is open.
	if w.finding && c.Shortcut(0, ui.KeyEscape) {
		w.closeFind()
	}
	// Keys that type text belong to the fields: these work while no field
	// had the focus in the last frame.
	typing := w.typing
	w.typing = false
	if w.commitOpen || w.paletteOpen || w.dialogOpen || w.help || w.settingsOpen || typing || !reviewBuilt {
		return
	}
	if c.Shortcut(0, ui.KeyJ) || c.Shortcut(ui.Ctrl, ui.KeyDown) {
		w.nextHunk(1)
	}
	if c.Shortcut(0, ui.KeyK) || c.Shortcut(ui.Ctrl, ui.KeyUp) {
		w.nextHunk(-1)
	}
	if w.selHunk >= 0 && c.Shortcut(0, ui.KeyEscape) {
		w.selFile, w.selHunk = -1, -1
	}
	if c.Shortcut(ui.Alt, ui.KeyZ) {
		toggleWrap()
	}
	if c.Shortcut(ui.Shift, ui.KeySlash) {
		w.help = true
	}
}

// welcome is the window shown without a repository.
type welcome struct {
	err error
}

func (v *welcome) view(c *ui.Context) {
	applyUIType(c)
	t := c.Theme()
	pal := paletteFor(t)
	c.Root().Background(pal.appBg).LetterSpacing(textSpacing)
	bar := c.TitleBar()
	ui.Box(c).Height(max(bar.Height, 40)).DragWindow().FillWidth()
	title := locales.WelcomeTitle()
	detail := locales.WelcomeDetail()
	if v.err != nil && !errors.Is(v.err, git.ErrNotRepository) {
		title, detail = locales.ErrUnableToRead(), errorText(v.err)
	} else if v.err != nil {
		title = locales.WelcomeNoRepoTitle()
		detail = locales.WelcomeNoRepoDetail()
	}
	emptyPanel(c, pal, title, detail, func() {
		if ui.PrimaryButton(c, locales.FileOpenFolder()).Clicked() {
			openFolder()
		}
	})
}
