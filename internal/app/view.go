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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// view shows the window: the sidebar, the toolbar and the main area, and
// the overlays over them.
func (w *window) view() {
	c := ui.Current()
	applyUIType(c)
	// The sidebar's tab control writes the signal: the model's tab follows
	// it, as for the source it shows.
	ui.Watch(w.tabV.Get, func(tab, _ int) {
		if w.tab != tab {
			w.tab = tab
		}
	})
	if debugFrames {
		start := time.Now()
		defer func() {
			d := time.Since(start)
			if since := time.Since(w.switchedAt); since < 3*time.Second {
				log.Printf("mount %v after the switch: view %v (files %d, rows %d, loading %v)", since, d, len(w.files), len(w.rows), w.loading)
			} else if d > 4*time.Millisecond {
				log.Printf("slow mount: %v (rows %d)", d, len(w.rows))
			}
		}()
	}
	w.mainV = ui.NewMemo(w.computeMain)
	// The find bar's matches are found before the toolbar builds, which
	// shows how many there are.
	if len(w.files) > 0 && w.loadErr == nil && w.query != w.matchesFor && (w.finding || w.matchesFor != "") {
		w.updateMatches()
		w.publishRows()
	}
	// Thinking: a load that takes long shows that it does.
	ui.Watch(func() bool { return w.loadingV.Get() && len(w.filesV.Get()) == 0 }, func(waiting, _ bool) {
		if !waiting {
			w.thinkingV.Set(false)
			return
		}
		c.After(thinkingDelay, func() {
			if w.loadingV.Peek() && len(w.filesV.Peek()) == 0 {
				w.thinkingV.Set(true)
			}
		})
	})
	// On macOS, the window shows the sidebar's material where nothing is
	// drawn. Elsewhere it would show black, as under the translucent edge
	// of the sidebar, so the sidebar's color is drawn there instead. The
	// root's tracking reaches every text of the interface.
	c.Root().Style(s.Background(w.sidebarBg()), s.LetterSpacing(textSpacing))

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.DynamicOn(func() bool { return settingsV.Get().SidebarPosition == "right" }, func(right bool) {
			ui.Show(func() bool { return w.sidebarShownV.Get() }, func() {
				if !right {
					w.sidebar(c)
					w.sidebarResizer(c)
				}
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Background(pal.appBg)).Children(func() {
				w.toolbar(c)
				w.mainArea(c)
			})
			ui.Show(func() bool { return w.sidebarShownV.Get() }, func() {
				if right {
					w.sidebarResizer(c)
					w.sidebar(c)
				}
			})
		})
	})
	w.shortcuts(c)
	w.palette(c)
	w.sourceDialog(c)
	w.shortcutsHelp(c)
	w.settingsPage(c)
}

// computeMain is what the main area shows, from the state of the window.
func (w *window) computeMain() mainState {
	if w.tabV.Get() == 2 {
		return mainFiles
	}
	if w.commitOpenV.Get() && w.sourceV.Get().kind == sourceWorkingTree {
		return mainCommit
	}
	if w.loadErrV.Get() != nil {
		return mainError
	}
	if w.loadingV.Get() && len(w.filesV.Get()) == 0 {
		if w.thinkingV.Get() {
			return mainThinking
		}
		return mainWaiting
	}
	if len(w.filesV.Get()) == 0 || len(w.rowsV.Get()) == 0 {
		return mainEmpty
	}
	return mainDiff
}

// debugFrames logs the mounts that take long.
var debugFrames = os.Getenv("GODIFF_DEBUG") != ""

// tabBarShown reports whether the frame draws the tab bar above the
// review.
func (w *window) tabBarShown() bool {
	if w.frame == nil {
		return false
	}
	return !w.frame.soloV.Get() || len(w.frame.tabsV.Get()) > 1
}

// toolbar is the bar along the top of the review, which drags the window.
func (w *window) toolbar(c *ui.Context) {
	// The traffic lights sit along the top, in the sidebar where it is on
	// the left, or else in this bar.
	leftPad := func() float32 {
		bar := c.TitleBar().Get()
		sidebarRight := w.sidebarShownV.Get() && settingsV.Get().SidebarPosition == "right"
		if !w.sidebarShownV.Get() || sidebarRight {
			return bar.Left + 8
		}
		return 14
	}
	rightPad := func() float32 {
		bar := c.TitleBar().Get()
		sidebarRight := w.sidebarShownV.Get() && settingsV.Get().SidebarPosition == "right"
		right := float32(12)
		if !sidebarRight {
			right += bar.Right
		}
		return right
	}
	ui.Row().Style(s.Height(titleBarHeight()), s.Align(s.Center), s.Padding(func() s.Edges { return s.Pad(0, rightPad(), 0, leftPad()) }), s.Gap(8),
		s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.cardBorder),
		s.Background(pal.headerBg.Alpha(0.6))).DragWindow().Children(func() {
		ui.Show(func() bool { return !w.sidebarShownV.Get() }, func() { w.sidebarToggle() })
		ui.DynamicOn(w.tabBarShown, func(shown bool) {
			if shown && w.frame != nil {
				// The projects' tabs take the place of the repository's name,
				// each with the branch it reviews.
				w.frame.tabs(c)
				return
			}
			// The repository: its name, where it is, and its branch.
			ui.Column().Style(s.Gap(1), s.Shrink(1), s.MinWidth(0)).Tooltip(w.repo.Root).Children(func() {
				ui.Text(filepath.Base(w.repo.Root)).Style(s.FontSize(uiSize(14)), s.SingleLine(true))
				ui.Text(filepath.Dir(abbreviateHome(w.repo.Root))).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			ui.Show(func() bool { return w.branchV.Get() != "" }, func() {
				ui.DynamicOn(w.branchV.Get, func(br string) {
					chip(iconBranch, br, s.Palette.TextMuted).Tooltip(locales.BranchTooltip(br))
				})
			})
		})
		ui.DynamicOn(w.sourceV.Get, func(src source) {
			switch src.kind {
			case sourceCommit:
				chip(iconCommit, shortHash(src.ref), pal.ref).Style(s.Font(w.codeFont())).Tooltip(src.ref)
			case sourceBranch:
				chip(iconBranch, locales.BranchCompare(src.ref), pal.ref)
			}
		})
		ui.Show(func() bool { return w.loadingV.Get() && len(w.filesV.Get()) > 0 }, func() {
			ui.Spinner().Style(s.Width(14), s.Height(14)).Label(locales.Loading())
		})
		ui.Spacer()
		ui.Show(func() bool { return !w.commitOpenV.Get() }, func() {
			// The find field takes the place of its button, the refresh,
			// the grouping and the layout. The Files tab reads one file
			// rather than the diffs, so only the refresh is its own.
			ui.Show(func() bool { return w.tabV.Get() != 2 }, func() {
				ui.DynamicOn(w.findingV.Get, func(finding bool) {
					if finding {
						w.findField(c)
						return
					}
					iconButton(iconSearch, locales.FindInDiffsTip()).OnClick(func() {
						w.finding = true
						w.findingV.Set(true)
					})
				})
			})
			iconButton(iconRefresh, locales.RefreshChangesTip()).OnClick(func() { w.refresh() })
			ui.Show(func() bool { return w.tabV.Get() != 2 }, func() {
				w.groupControl(c)
				w.layoutControl(c)
			})
		})
	})
}

// findField is the find in the diffs, in the toolbar: a field, how many
// matches there are, and the buttons moving between them. It takes the
// focus as it opens.
func (w *window) findField(c *ui.Context) {
	// It shrinks before the controls beside it are pushed out of the
	// window, as the sidebar leaves little of a narrow one.
	box := ui.Row().Style(s.Height(28), s.Width(268), s.Shrink(1), s.MinWidth(120), s.Padding(0, 5, 0, 8), s.Gap(5), s.Radius(7),
		s.Background(colField), s.FocusWithin(s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Focus.Alpha(0.45)})))
	box.Children(func() {
		ui.Icon(iconSearch).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted))
		in := ui.TextInputBase(w.queryV).Placeholder(locales.FindInDiffs())
		in.OnChange(func() {
			// A new query starts at its first match.
			w.query = w.queryV.Peek()
			w.match = 0
			w.matchV.Set(0)
			w.updateMatches()
			w.showMatch()
		})
		in.OnSubmit(func() { w.stepMatch(1) })
		in.Style(s.FontSize(13), s.Grow(1), s.MinWidth(0)).Label(locales.FindInDiffs()).AutoFocus()
		ui.Show(func() bool { return strings.TrimSpace(w.queryV.Get()) != "" }, func() {
			ui.Text(func() string {
				label := locales.FindNoMatches()
				if n := len(w.matchesV.Get()); n > 0 {
					label = fmt.Sprintf("%d/%d", w.matchV.Get()+1, n)
				}
				return label
			}).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		})
		nav := func(svg *ui.SVG, tip string, d int) {
			b := ui.ButtonBase().Style(s.Width(22), s.Height(22), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.Background(colHoverSoft))).Label(tip).Tooltip(tip).Disabled(func() bool { return len(w.matchesV.Get()) == 0 })
			b.OnClick(func() { w.stepMatch(d) })
			b.Children(func() { ui.Icon(svg).Style(s.FontSize(uiSize(13))) })
		}
		nav(iconArrowUp, locales.FindPreviousTip(), -1)
		nav(iconArrowDown, locales.FindNextTip(), 1)
		iconButton(iconClose, locales.FindCloseTip()).Style(s.Width(22), s.Height(22), s.FontSize(0)).OnClick(w.closeFind)
		// Escape closes the find field.
		ui.Shortcut(0, ui.KeyEscape, w.closeFind)
	})
}

// stepMatch moves the current match by d, round the ends, and shows it.
func (w *window) stepMatch(d int) {
	if len(w.matches) == 0 {
		return
	}
	w.match = (w.match + d + len(w.matches)) % len(w.matches)
	w.matchV.Set(w.match)
	w.showMatch()
}

// closeFind closes the find bar, and shows every file again.
func (w *window) closeFind() {
	w.finding = false
	w.findingV.Set(false)
	w.query, w.match = "", 0
	w.queryV.Set("")
	w.matchV.Set(0)
	w.publishRows()
	w.publishTree()
}

// chip is a label in a pill, as the branch.
func chip(svg *ui.SVG, label string, color s.Color) ui.Element {
	return ui.Row().Style(s.Gap(5), s.Padding(3, 8), s.Radius(12), s.Background(colChip),
		s.BorderWidth(1), s.BorderColor(colChipBorder), s.TextColor(color), s.Shrink(1), s.MinWidth(0), s.MaxWidth(240)).Children(func() {
		ui.Icon(svg).Style(s.FontSize(uiSize(13)))
		ui.Text(label).Style(s.FontSize(uiSize(13)), s.SingleLine(true))
	})
}

// layoutControl switches between split and unified diffs.
func (w *window) layoutControl(c *ui.Context) {
	initial := 0
	if !w.split() {
		initial = 1
	}
	choice := ui.NewSignal(initial)
	seg := ui.SegmentedBase(choice)
	seg.Group.Style(s.Padding(2), s.Gap(2), s.Radius(8), s.Background(colTrack)).Label(locales.SettingsDiffLayout()).Children(func() {
		for _, it := range []struct {
			icon *ui.SVG
			name string
		}{{iconSplit, locales.DiffSplit()}, {iconUnified, locales.DiffUnified()}} {
			seg.Segment().Style(s.Width(30), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Checked(s.Background(s.Palette.Surface), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadowSoft}), s.TextColor(s.Palette.Text)), s.Hover(s.Background(colChip))).Label(it.name).Tooltip(it.name).Children(func() {
				ui.Icon(it.icon).Style(s.FontSize(uiSize(15)))
			})
		}
	})
	ui.Watch(choice.Get, func(v, prev int) {
		if v == prev {
			return
		}
		split := v == 0
		if split != w.split() {
			toggleLayout()
		}
	})
	ui.Watch(func() bool { return settingsV.Get().DiffStyle != "unified" }, func(split, _ bool) {
		want := 0
		if !split {
			want = 1
		}
		if choice.Peek() != want {
			choice.Set(want)
		}
	})
}

// mainArea shows the review, the commit view, the file the Files tab
// chose, or why there is nothing.
func (w *window) mainArea(c *ui.Context) {
	ui.DynamicOn(w.mainV.Get, func(st mainState) {
		switch st {
		case mainFiles:
			w.filesView(c)
		case mainCommit:
			w.commitView(c)
		case mainError:
			emptyPanel(func() string { return locales.ErrUnableToRead() }, func() string { return errorText(w.loadErrV.Get()) }, nil)
		case mainThinking:
			w.commitBanner(c)
			w.thinking()
		case mainWaiting:
			w.commitBanner(c)
			ui.Box().Style(s.Grow(1))
		case mainEmpty:
			w.scopeBar(c)
			w.emptyState(c)
		default:
			w.scopeBar(c)
			w.diffSurface(c)
		}
	})
}

// emptyState says why there is nothing to review, with the ways to fill
// it.
func (w *window) emptyState(c *ui.Context) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Column().Style(s.MaxWidth(520), s.Padding(28), s.Gap(10), s.Radius(16), s.Background(pal.headerBg),
			s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Align(s.Center)).Children(func() {
			ui.Icon(iconFileDiff).Style(s.FontSize(uiSize(28)), s.TextColor(s.Palette.TextMuted))
			title := func() string {
				if len(w.filesV.Get()) > 0 {
					if w.searching() {
						return locales.NoMatchesInDiffs()
					}
					return locales.NoMatchingFiles()
				}
				switch w.sourceV.Get().kind {
				case sourceCommit:
					return locales.NoChangesInCommit()
				case sourceBranch:
					return locales.NoChanges()
				}
				return locales.NoLocalChanges()
			}
			detail := func() string {
				if len(w.filesV.Get()) > 0 {
					detail := strings.TrimSpace(w.filterV.Get())
					if w.searching() {
						detail = strings.TrimSpace(w.queryV.Get())
					}
					if detail == "" {
						detail = locales.WhitespaceHidden()
					}
					return detail
				}
				switch src := w.sourceV.Get(); src.kind {
				case sourceCommit:
					return shortHash(src.ref)
				case sourceBranch:
					return src.ref
				}
				return abbreviateHome(w.repo.Root)
			}
			ui.Text(title).Style(s.FontSize(uiSize(15)), s.TextAlign(s.Center))
			ui.Show(func() bool { return detail() != "" }, func() {
				ui.Text(detail).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.Cursor(s.CursorText)).Selectable()
			})
			ui.Show(func() bool {
				return len(w.filesV.Get()) == 0 && w.sourceV.Get().kind == sourceWorkingTree
			}, func() {
				ui.Row().Style(s.Gap(8), s.Margin(6, 0, 0)).Children(func() {
					ui.Button(locales.CmdShowHistory()).OnClick(func() {
						w.setTab(1)
						w.sidebarShown = true
						w.sidebarShownV.Set(true)
					})
				})
			})
		})
	})
}

// commitBanner shows the message of the commit reviewed while its
// changes load, as soon as the history knows it.
func (w *window) commitBanner(c *ui.Context) {
	ui.Show(func() bool {
		return w.sourceV.Get().kind == sourceCommit && w.commitV.Get() != nil
	}, func() {
		cm := w.commitV.Peek()
		ui.Box().Style(s.Margin(11, 12, 0, 12)).Children(func() {
			w.commitMessage(c, cm)
		})
	})
}

// commitMessage shows the message of the commit reviewed.
func (w *window) commitMessage(c *ui.Context, cm *git.Commit) ui.Element {
	return ui.Column().Style(s.Padding(12, 16), s.Gap(6), s.Radius(cardRadius), s.Background(pal.headerBg),
		s.BorderWidth(1), s.BorderColor(pal.cardBorder)).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Avatar(cm.Author, nil).Style(s.Width(26), s.Height(26))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(cm.Subject).Style(s.FontSize(uiSize(14)), s.SingleLine(true), s.Cursor(s.CursorText)).Selectable()
				ui.Text(func() string {
					return locales.CommittedBy(cm.Author, relativeTime(c.Now(), cm.Time))
				}).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted)).Tooltip(cm.Email + " · " + cm.Time.Format("Mon Jan 2 15:04:05 2006"))
			})
			ui.Text(shortHash(cm.Hash)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.TextColor(pal.ref), s.Cursor(s.CursorText)).Selectable()
		})
		if cm.Body != "" {
			ui.Text(cm.Body).Style(s.FontSize(uiSize(14)), s.Cursor(s.CursorText), s.Padding(4, 0, 0, 36), s.TextColor(s.Palette.Text.Alpha(0.85))).Selectable()
		}
	})
}

// emptyPanel says why there is nothing to show.
func emptyPanel(title, detail func() string, actions func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Column().Style(s.MaxWidth(520), s.Padding(28), s.Gap(10), s.Radius(16), s.Background(pal.headerBg),
			s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Align(s.Center)).Children(func() {
			ui.Icon(iconFileDiff).Style(s.FontSize(uiSize(28)), s.TextColor(s.Palette.TextMuted))
			ui.Text(title).Style(s.FontSize(uiSize(15)), s.TextAlign(s.Center))
			ui.Show(func() bool { return detail() != "" }, func() {
				ui.Text(detail).Style(s.FontSize(uiSize(14)), s.Font(defaultCodeFont), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.Cursor(s.CursorText)).Selectable()
			})
			if actions != nil {
				ui.Row().Style(s.Gap(8), s.Margin(6, 0, 0)).Children(actions)
			}
		})
	})
}

// thinkingDelay is how long a load goes before the window says so.
const thinkingDelay = 200 * time.Millisecond

// thinking shows that the changes are loading.
func (w *window) thinking() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		pulse := ui.AnimateTo(func() float32 {
			if w.thinkingV.Get() {
				return 1
			}
			return 0
		}, ui.Animation{Duration: 1600 * time.Millisecond})
		_ = pulse
		label := ui.Text(locales.Thinking()).Style(s.Italic(true), s.FontSize(uiSize(14)), s.Font(defaultCodeFont),
			s.TextColor(s.Palette.TextMuted), s.Opacity(func() float32 {
				v := pulse.Get()
				return 0.5 + 0.5*v
			}))
		_ = label
	})
}

// shortcuts registers the window's keys that the menus do not.
func (w *window) shortcuts(c *ui.Context) {
	if w.frame != nil {
		ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { w.frame.cycleTab(-1) })
		ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { w.frame.cycleTab(1) })
	}
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyP, func() {
		w.paletteOpenAt(!w.paletteOpenV.Peek())
	})
}

// welcome is the window shown without a repository.
type welcome struct {
	err error
}

func (v *welcome) view() {
	c := ui.Current()
	applyUIType(c)
	c.Root().Style(s.Background(pal.appBg), s.LetterSpacing(textSpacing))
	ui.Box().Style(s.Height(titleBarHeight()), s.Width(s.Fill)).DragWindow()
	title, detail := func() string { return locales.WelcomeTitle() }, func() string { return locales.WelcomeDetail() }
	if v.err != nil && !errors.Is(v.err, git.ErrNotRepository) {
		title = func() string { return locales.ErrUnableToRead() }
		detail = func() string { return errorText(v.err) }
	} else if v.err != nil {
		title = func() string { return locales.WelcomeNoRepoTitle() }
		detail = func() string { return locales.WelcomeNoRepoDetail() }
	}
	emptyPanel(title, detail, func() {
		ui.PrimaryButton(locales.FileOpenFolder()).OnClick(openFolder)
	})
}
