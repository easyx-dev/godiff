package app

import (
	"strings"

	"github.com/easyx-dev/godiff/internal/config"
	"github.com/easyx-dev/godiff/internal/editor"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// command is an action of the command bar.
type command struct {
	title string
	hint  string // a description, or the shortcut
	keys  string
	run   func()
}

// paletteItem is a row of the command bar, as it shows.
type paletteItem struct {
	idx   int
	title string
	hint  string
	keys  string
}

// commands lists the command bar's actions, in its order.
func (w *window) commands() []command {
	selected := ""
	if w.current >= 0 && w.current < len(w.files) {
		selected = w.files[w.current].Path
	}
	layout := locales.CmdSwitchToUnified()
	if !w.split() {
		layout = locales.CmdSwitchToSplit()
	}
	wrap := locales.CmdEnableWordWrap()
	if w.settings.WordWrap {
		wrap = locales.CmdDisableWordWrap()
	}
	whitespace := locales.CmdShowWhitespace()
	if w.settings.ShowWhitespace {
		whitespace = locales.CmdHideWhitespace()
	}
	return []command{
		{title: locales.CmdFocusFilter(), keys: ui.ShortcutText(ui.Cmd, ui.KeyP), run: w.focusFilter},
		{title: locales.EditFindInDiffs(), keys: ui.ShortcutText(ui.Cmd, ui.KeyF), run: func() {
			if w.tabV.Peek() == 2 {
				w.fileFind()
				return
			}
			w.finding = true
			w.findingV.Set(true)
		}},
		{title: locales.CmdOpenCommit(), hint: locales.CmdOpenCommitHint(), run: func() { w.openDialog(dialogCommit) }},
		{title: locales.CmdOpenBranch(), hint: locales.CmdOpenBranchHint(), run: func() { w.openDialog(dialogBranch) }},
		{title: locales.CmdOpenFolder(), keys: ui.ShortcutText(ui.Cmd, ui.KeyO), run: openFolder},
		{title: locales.TabNew(), keys: ui.ShortcutText(ui.Cmd, ui.KeyT), run: openFolder},
		{title: locales.TabClose(), keys: ui.ShortcutText(ui.Cmd, ui.KeyW), run: func() {
			if w.frame != nil {
				w.frame.closeCurrent()
			}
		}},
		{title: locales.CmdShowChanges(), run: func() { w.setTab(0); w.setSidebarShown(true) }},
		{title: locales.CmdShowHistory(), run: func() { w.setTab(1); w.setSidebarShown(true) }},
		{title: locales.CmdShowFiles(), run: func() { w.setTab(2); w.setSidebarShown(true) }},
		{title: locales.CmdGroupByKind(), run: func() { w.setGrouping(groupKind) }},
		{title: locales.CmdUngroup(), run: func() { w.setGrouping(groupNone) }},
		{title: locales.CmdWorkingTree(), run: func() { w.setSource(w.launchWorkTree()) }},
		{title: locales.FileCommit(), run: func() {
			if w.sourceV.Peek().kind == sourceWorkingTree && !w.commitOpenV.Peek() {
				w.toggleCommit()
			}
		}},
		{title: locales.CmdToggleViewed(), hint: selected, run: func() {
			if w.current >= 0 && w.current < len(w.files) {
				f := w.files[w.current]
				w.setViewed(f, !w.isViewed(f))
			}
		}},
		{title: locales.FileOpenInEditor(), hint: selected, keys: ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyO), run: w.openCurrent},
		{title: locales.ViewToggleSidebar(), keys: ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyB), run: w.toggleSidebar},
		{title: locales.DiffCollapseAll(), run: func() { w.setAllCollapsed(true) }},
		{title: locales.DiffExpandAll(), run: func() { w.setAllCollapsed(false) }},
		{title: locales.CmdToggleLayout(), hint: layout, run: toggleLayout},
		{title: locales.CmdToggleWordWrap(), hint: wrap, keys: ui.ShortcutText(ui.Alt, ui.KeyZ), run: toggleWrap},
		{title: locales.CmdToggleWhitespace(), hint: whitespace, run: func() {
			cfg.Update(func(s *Settings) { s.ShowWhitespace = !s.ShowWhitespace })
		}},
		{title: locales.CmdIncreaseFont(), keys: "⌘+", run: func() { changeFontSize(1) }},
		{title: locales.CmdDecreaseFont(), keys: "⌘-", run: func() { changeFontSize(-1) }},
		{title: locales.CmdResetFont(), keys: ui.ShortcutText(ui.Cmd, ui.Key0), run: func() { changeFontSize(0) }},
		{title: locales.AppSettings(), keys: ui.ShortcutText(ui.Cmd, ui.KeyComma), run: w.openSettings},
		{title: locales.CmdOpenConfig(), run: openConfig},
		{title: locales.ViewRefreshChanges(), keys: ui.ShortcutText(ui.Cmd, ui.KeyR), run: w.refresh},
		{title: locales.MenuKeyboardShortcuts(), keys: "⇧?", run: func() { w.setHelp(true) }},
	}
}

func toggleLayout() {
	cfg.Update(func(s *Settings) {
		if s.DiffStyle == "split" {
			s.DiffStyle = "unified"
		} else {
			s.DiffStyle = "split"
		}
	})
}

func toggleWrap() { cfg.Update(func(s *Settings) { s.WordWrap = !s.WordWrap }) }

// changeFontSize makes the code larger or smaller, or resets it with 0.
func changeFontSize(delta int) {
	cfg.Update(func(s *Settings) {
		if delta == 0 {
			s.CodeFontSize = config.DefaultSettings().CodeFontSize
		} else {
			s.CodeFontSize += delta
		}
	})
}

func openConfig() {
	path := cfg.Ensure()
	go func() {
		if err := editor.Open(cfg.Get().EditorCommand, "", path, 0); err != nil {
			mygo.Dialog.Error(locales.ErrOpenConfigFile(), err.Error())
		}
	}()
}

// focusFilter shows the sidebar's filter field with the focus.
func (w *window) focusFilter() {
	w.setSidebarShown(true)
	if w.tab == 2 {
		w.browse.filterFocusV.Set(true)
		return
	}
	w.setTab(0)
	w.filterFocusV.Set(true)
}

func (w *window) openCurrent() {
	if w.tab == 2 {
		if w.browse.filePath != "" {
			w.openInEditor(w.browse.filePath, 0)
		}
		return
	}
	if w.current >= 0 && w.current < len(w.files) {
		f := w.files[w.current]
		w.openInEditor(f.Path, firstLine(f))
	}
}

// setSidebarShown shows or hides the sidebar.
func (w *window) setSidebarShown(shown bool) {
	if w.sidebarShown == shown {
		return
	}
	w.sidebarShown = shown
	w.sidebarShownV.Set(shown)
	if shown && w.sidebarWidth < sidebarMin {
		w.sidebarWidth = sidebarDefault
		w.sidebarWidthV.Set(w.sidebarWidth)
	}
	go state.SetLayout(w.sidebarWidth, shown)
}

// setHelp shows or hides the keyboard shortcuts.
func (w *window) setHelp(on bool) {
	w.help = on
	w.helpV.Set(on)
}

// paletteOpenAt opens the command bar.
func (w *window) paletteOpenAt(on bool) {
	w.paletteOpen = on
	w.paletteOpenV.Set(on)
	if on {
		w.paletteQuery = ""
		w.paletteQueryV.Set("")
		w.paletteRow = 0
		w.paletteRowV.Set(0)
		w.publishPalette()
	}
}

// publishPalette gives the command bar the commands of its query.
func (w *window) publishPalette() {
	q := strings.TrimSpace(w.paletteQuery)
	var items []paletteItem
	for _, cmd := range w.commands() {
		if cmd.run != nil && fuzzyMatch(cmd.title, q) {
			items = append(items, paletteItem{idx: len(items), title: cmd.title, hint: cmd.hint, keys: cmd.keys})
		}
	}
	if w.paletteRow >= len(items) {
		w.paletteRow = max(len(items)-1, 0)
		w.paletteRowV.Set(w.paletteRow)
	}
	w.paletteCmdsV.Set(items)
}

// runPaletteCommand runs the command of a title.
func (w *window) runPaletteCommand(title string) {
	for _, cmd := range w.commands() {
		if cmd.title == title && cmd.run != nil {
			w.paletteOpenAt(false)
			cmd.run()
			return
		}
	}
}

// palette shows the command bar while it is open.
func (w *window) palette(c *ui.Context) {
	ui.DialogBase(w.paletteOpenV, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(colOverlay), s.Justify(s.Start), s.Padding(120, 0, 0, 0))
		panel.Style(s.Width(560), s.MaxHeight(440), s.Radius(16), s.Background(pal.headerBg), s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Shadow(s.BoxShadow{Y: 20, Blur: 60, Color: colShadow}), s.Overflow(s.Clip)).Label(locales.KeyCommandBar())
		// It opens anew as it opens: the commands are those of the query.
		w.publishPalette()
		ui.Row().Style(s.Padding(10, 14), s.Gap(10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.cardBorder)).Children(func() {
			ui.Icon(iconCommand).Style(s.FontSize(uiSize(16)), s.TextColor(s.Palette.TextMuted))
			input := ui.TextInputBase(w.paletteQueryV).Placeholder(locales.PalettePlaceholder())
			input.OnChange(func() {
				w.paletteQuery = w.paletteQueryV.Peek()
				w.paletteRow = 0
				w.paletteRowV.Set(0)
				w.publishPalette()
			})
			input.OnSubmit(func() {
				row := w.paletteRowV.Peek()
				items := w.paletteCmdsV.Peek()
				if row >= 0 && row < len(items) {
					w.runPaletteCommand(items[row].title)
				}
			})
			input.Style(s.FontSize(uiSize(15)), s.Grow(1)).Label("Command").AutoFocus()
			input.OnKey(func(ev ui.KeyEvent) bool {
				items := w.paletteCmdsV.Peek()
				if len(items) == 0 {
					return false
				}
				switch ev.Key {
				case ui.KeyDown:
					w.paletteRow = (w.paletteRowV.Peek() + 1) % len(items)
					w.paletteRowV.Set(w.paletteRow)
					if w.paletteList != nil {
						w.paletteList.ScrollTo(w.paletteRow, s.Start)
					}
					return true
				case ui.KeyUp:
					w.paletteRow = (w.paletteRowV.Peek() - 1 + len(items)) % len(items)
					w.paletteRowV.Set(w.paletteRow)
					if w.paletteList != nil {
						w.paletteList.ScrollTo(w.paletteRow, s.Start)
					}
					return true
				}
				return false
			})
		})
		list := ui.List(w.paletteCmdsV, func(it paletteItem) int { return it.idx }, func(it paletteItem, lr ui.ListRow) {
			item := ui.Row().Style(s.MinHeight(34), s.Padding(6, 10), s.Gap(8), s.Radius(8), s.Cursor(s.CursorPointer))
			item.OnHover(func(in bool) {
				if in && it.idx != w.paletteRowV.Peek() {
					w.paletteRow = it.idx
					w.paletteRowV.Set(w.paletteRow)
				}
			})
			item.OnClick(func() { w.runPaletteCommand(it.title) })
			item.Children(func() {
				ui.Text(it.title).Style(s.FontSize(uiSize(14)), s.NoShrink(true))
				ui.Show(func() bool { return it.hint != "" }, func() {
					ui.Text(it.hint).Style(s.FontSize(uiSize(13)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
						s.TextColor(s.Palette.TextMuted))
				})
				ui.Spacer()
				ui.Show(func() bool { return it.keys != "" }, func() {
					ui.Text(it.keys).Style(s.FontSize(uiSize(12)), s.Padding(2, 6), s.Radius(5), s.NoShrink(true),
						s.Background(pal.pill), s.TextColor(s.Palette.TextMuted))
				})
			})
		}).Select(w.paletteRowV).KeepAccent().Style(s.Padding(6), s.MaxHeight(380))
		w.paletteList = list
		list.Children(func() {
			ui.Show(func() bool { return len(w.paletteCmdsV.Get()) == 0 }, func() {
				ui.Text(locales.PaletteNoMatch()).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted), s.Padding(12))
			})
		})
	})
	// The chosen row shows in the accent: styled as chosen by the list's
	// state. (See the segment styles.)
}

// dialogKind is what the open dialog asks for.
type dialogKind uint8

const (
	dialogNone dialogKind = iota
	dialogCommit
	dialogBranch
)

func (w *window) openDialog(k dialogKind) {
	w.dialog = k
	w.dialogOpen = true
	w.dialogOpenV.Set(true)
	w.dialogValue = ""
	w.dialogValueV.Set("")
	w.dialogErr = ""
	w.dialogErrV.Set("")
}

// sourceDialog asks for a commit or a branch to review.
func (w *window) sourceDialog(c *ui.Context) {
	ui.DialogBase(w.dialogOpenV, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(colOverlay))
		title, desc, label, placeholder := locales.CmdOpenCommit(), locales.DialogOpenCommitDesc(), locales.DialogCommitLabel(), locales.DialogCommitPlaceholder()
		if w.dialog == dialogBranch {
			title, desc, label, placeholder = locales.CmdOpenBranch(), locales.DialogOpenBranchDesc(), locales.DialogBranchLabel(), locales.DialogBranchPlaceholder()
		}
		open := func() {
			v := strings.TrimSpace(w.dialogValueV.Peek())
			if v == "" {
				if w.dialog == dialogBranch {
					w.dialogErr = locales.DialogEnterBranch()
				} else {
					w.dialogErr = locales.DialogEnterCommit()
				}
				w.dialogErrV.Set(w.dialogErr)
				return
			}
			if w.dialogBusyV.Peek() {
				return
			}
			// git answers off the main thread.
			kind := w.dialog
			w.dialogBusy = true
			w.dialogBusyV.Set(true)
			w.background(func() {
				hash, err := w.repo.Resolve(v)
				w.update(func() {
					w.dialogBusy = false
					w.dialogBusyV.Set(false)
					if !w.dialogOpenV.Peek() || w.dialog != kind {
						return
					}
					switch {
					case err != nil && kind == dialogBranch:
						w.dialogErr = locales.DialogBranchMissing(v)
						w.dialogErrV.Set(w.dialogErr)
					case err != nil:
						w.dialogErr = err.Error()
						w.dialogErrV.Set(w.dialogErr)
					case kind == dialogCommit:
						w.dialogOpen = false
						w.dialogOpenV.Set(false)
						w.setSource(source{kind: sourceCommit, ref: hash})
					default:
						w.dialogOpen = false
						w.dialogOpenV.Set(false)
						w.setSource(source{kind: sourceBranch, ref: v})
					}
				})
			})
		}
		panel.Style(s.Width(420), s.Padding(20), s.Gap(14), s.Radius(16), s.Background(pal.headerBg),
			s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Shadow(s.BoxShadow{Y: 20, Blur: 60, Color: colShadow}))
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(uiSize(16)))
			ui.Text(desc).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted))
		})
		ui.Field(label, func() {
			in := ui.TextInputBase(w.dialogValueV).Placeholder(placeholder)
			in.OnChange(func() { w.dialogValue = w.dialogValueV.Peek() })
			in.OnSubmit(open)
			in.Style(s.Font(w.codeFont())).Label(label).AutoFocus()
			ui.Show(func() bool { return w.dialogErrV.Get() != "" }, func() {
				ui.Text(func() string { return w.dialogErrV.Get() }).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.Danger))
			})
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.DialogCancel()).OnClick(func() {
				w.dialogOpen = false
				w.dialogOpenV.Set(false)
			})
			b := ui.PrimaryButton(func() string {
				if w.dialogBusyV.Get() {
					return locales.DialogOpening()
				}
				return locales.DialogOpen()
			}).Disabled(func() bool { return w.dialogBusyV.Get() })
			b.OnClick(open)
		})
	})
}

// shortcutsHelp lists the keyboard shortcuts.
func (w *window) shortcutsHelp(c *ui.Context) {
	groups := []struct {
		title string
		keys  [][2]string
	}{
		{locales.ShortcutsNavigation(), [][2]string{{locales.KeyCommandBar(), "⌘K"}, {locales.FilterFiles(), "⌘P"}, {locales.KeyShowFiles(), "⌘3"}, {locales.KeyNextHunk(), "J"}, {locales.KeyPreviousHunk(), "K"},
			{locales.KeyToggleSidebar(), "⌘⇧B"}, {locales.KeyToggleWordWrap(), "⌥Z"}, {locales.OpenInEditorTip(), "⌘⇧O"}, {locales.KeyRefreshChanges(), "⌘R"}}},
		{locales.ShortcutsSearch(), [][2]string{{locales.FindInDiffs(), "⌘F"}, {locales.KeyNextMatch(), "↩"}, {locales.KeyPreviousMatch(), "⇧↩"}, {locales.KeyCloseSearch(), "Esc"}}},
		{locales.ShortcutsCode(), [][2]string{{locales.KeyBiggerText(), "⌘+"}, {locales.KeySmallerText(), "⌘-"}, {locales.KeyActualSize(), "⌘0"}}},
	}
	ui.Dialog(w.helpV, func(panel ui.Element) {
		panel.Style(s.Width(620), s.Padding(20), s.Gap(16), s.Radius(16), s.Background(pal.headerBg),
			s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Shadow(s.BoxShadow{Y: 20, Blur: 60, Color: colShadow}))
		ui.Column().Style(s.Gap(16)).Children(func() {
			ui.Row().Children(func() {
				ui.Text(locales.MenuKeyboardShortcuts()).Style(s.FontSize(uiSize(15)), s.Grow(1))
				ui.Button(locales.SettingsDone()).OnClick(func() { w.setHelp(false) })
			})
			ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(28), s.GapY(14)).Children(func() {
				for _, g := range groups {
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text(strings.ToUpper(g.title)).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted))
						for _, k := range g.keys {
							ui.Row().Style(s.MinHeight(26)).Children(func() {
								ui.Text(k[0]).Style(s.FontSize(uiSize(14)), s.Grow(1))
								ui.Text(k[1]).Style(s.FontSize(uiSize(12)), s.Padding(2, 6), s.Radius(5), s.Background(pal.pill))
							})
						}
					})
				}
			})
		})
	})
}
