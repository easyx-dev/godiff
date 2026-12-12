package app

import (
	"strings"

	"github.com/easyx-dev/godiff/internal/config"
	"github.com/easyx-dev/godiff/internal/editor"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// command is an action of the command bar.
type command struct {
	title string
	hint  string // a description, or the shortcut
	keys  string
	run   func()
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
			if w.tab == 2 {
				w.fileFind()
				return
			}
			w.finding = true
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
		{title: locales.CmdShowChanges(), run: func() { w.tab, w.sidebarShown = 0, true }},
		{title: locales.CmdShowHistory(), run: func() { w.tab, w.sidebarShown = 1, true }},
		{title: locales.CmdShowFiles(), run: func() { w.tab, w.sidebarShown = 2, true }},
		{title: locales.CmdGroupByKind(), run: func() { w.setGrouping(groupKind) }},
		{title: locales.CmdUngroup(), run: func() { w.setGrouping(groupNone) }},
		{title: locales.CmdWorkingTree(), run: func() { w.setSource(w.launchWorkTree()) }},
		{title: locales.FileCommit(), run: func() {
			if w.source.kind == sourceWorkingTree && !w.commitOpen {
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
		{title: locales.MenuKeyboardShortcuts(), keys: "⇧?", run: func() { w.help = true }},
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

func (w *window) focusFilter() {
	w.sidebarShown = true
	if w.tab == 2 {
		w.browse.filterFocus = true
		return
	}
	w.tab = 0
	w.filterFocus = true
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

// palette shows the command bar while it is open.
func (w *window) palette(c *ui.Context) {
	if !w.paletteOpen {
		w.paletteQuery = ""
		return
	}
	t := c.Theme()
	pal := paletteFor(t)
	q := strings.TrimSpace(w.paletteQuery)
	var cmds []command
	for _, cmd := range w.commands() {
		if cmd.run != nil && fuzzyMatch(cmd.title, q) {
			cmds = append(cmds, cmd)
		}
	}
	if w.paletteRow >= len(cmds) {
		w.paletteRow = len(cmds) - 1
	}
	if w.paletteRow < 0 && len(cmds) > 0 {
		w.paletteRow = 0
	}
	run := func(i int) {
		if i < 0 || i >= len(cmds) {
			return
		}
		w.paletteOpen = false
		w.paletteQuery = ""
		cmds[i].run()
	}
	ui.DialogBase(c, &w.paletteOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(colOverlay).Justify(ui.Start).Padding(120, 0, 0, 0)
		panel.Width(560).MaxHeight(440).Radius(16).Background(pal.headerBg).Border(1, pal.cardBorder).
			Shadow(0, 20, 60, 0, colShadow).Clip().Label(locales.KeyCommandBar())
		ui.Row(c).Padding(10, 14).Gap(10).BorderWidth(0, 0, 1, 0).BorderColor(pal.cardBorder).Children(func() {
			ui.Icon(c, iconCommand).FontSize(uiSize(16)).TextColor(t.TextMuted)
			input := ui.TextInputBase(c, &w.paletteQuery).Placeholder(locales.PalettePlaceholder()).Label("Command").FontSize(uiSize(15)).Grow(1).AutoFocus()
			if input.Changed() {
				w.paletteRow = 0
			}
			if input.Shortcut(0, ui.KeyDown) && len(cmds) > 0 {
				w.paletteRow = (w.paletteRow + 1) % len(cmds)
				w.paletteList.ScrollIntoView(w.paletteRow)
			}
			if input.Shortcut(0, ui.KeyUp) && len(cmds) > 0 {
				w.paletteRow = (w.paletteRow - 1 + len(cmds)) % len(cmds)
				w.paletteList.ScrollIntoView(w.paletteRow)
			}
			if input.Submitted() {
				run(w.paletteRow)
			}
		})
		w.paletteList.Key = func(i int) any { return cmds[i].title }
		ui.List(c, &w.paletteList, len(cmds), func(i int) {
			cmd := cmds[i]
			item := ui.Row(c).MinHeight(34).Padding(6, 10).Gap(8).Radius(8).Cursor(ui.CursorPointer)
			if item.Hovered() && w.paletteMoved(item) {
				w.paletteRow = i
			}
			if i == w.paletteRow {
				item.Background(t.Accent).TextColor(t.AccentText)
			}
			if item.Clicked() {
				run(i)
			}
			item.Children(func() {
				ui.Text(c, cmd.title).FontSize(uiSize(14)).Shrink(0)
				if cmd.hint != "" {
					hint := ui.Text(c, cmd.hint).FontSize(uiSize(13)).SingleLine().Shrink(1).MinWidth(0)
					if i != w.paletteRow {
						hint.TextColor(t.TextMuted)
					} else {
						hint.Opacity(0.8)
					}
				}
				ui.Spacer(c)
				if cmd.keys != "" {
					k := ui.Text(c, cmd.keys).FontSize(uiSize(12)).Padding(2, 6).Radius(5).Shrink(0)
					if i == w.paletteRow {
						k.Background(colOnAccentSoft)
					} else {
						k.Background(pal.pill).TextColor(t.TextMuted)
					}
				}
			})
		}).Padding(6).MaxHeight(380).Children(func() {
			if len(cmds) == 0 {
				ui.Text(c, locales.PaletteNoMatch()).FontSize(uiSize(14)).TextColor(t.TextMuted).Padding(12)
			}
		})
	})
	if !w.paletteOpen {
		w.paletteQuery = ""
	}
}

// paletteMoved reports whether the pointer moved over an item, so that a
// list scrolled under a still pointer keeps the row the keys chose.
func (w *window) paletteMoved(e ui.Element) bool {
	x, y, over := e.PointerPosition()
	if !over {
		return false
	}
	moved := x != w.palettePointer[0] || y != w.palettePointer[1]
	w.palettePointer = [2]float32{x, y}
	return moved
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
	w.dialogValue = ""
	w.dialogErr = ""
}

// sourceDialog asks for a commit or a branch to review.
func (w *window) sourceDialog(c *ui.Context) {
	t := c.Theme()
	if w.dialog == dialogNone {
		return
	}
	title, desc, label, placeholder := locales.CmdOpenCommit(), locales.DialogOpenCommitDesc(), locales.DialogCommitLabel(), locales.DialogCommitPlaceholder()
	if w.dialog == dialogBranch {
		title, desc, label, placeholder = locales.CmdOpenBranch(), locales.DialogOpenBranchDesc(), locales.DialogBranchLabel(), locales.DialogBranchPlaceholder()
	}
	open := func() {
		v := strings.TrimSpace(w.dialogValue)
		if v == "" {
			if w.dialog == dialogBranch {
				w.dialogErr = locales.DialogEnterBranch()
			} else {
				w.dialogErr = locales.DialogEnterCommit()
			}
			return
		}
		if w.dialogBusy {
			return
		}
		// git answers off the main thread.
		kind := w.dialog
		w.dialogBusy = true
		w.background(func() {
			hash, err := w.repo.Resolve(v)
			w.update(func() {
				w.dialogBusy = false
				if !w.dialogOpen || w.dialog != kind {
					return
				}
				switch {
				case err != nil && kind == dialogBranch:
					w.dialogErr = locales.DialogBranchMissing(v)
				case err != nil:
					w.dialogErr = err.Error()
				case kind == dialogCommit:
					w.dialogOpen = false
					w.setSource(source{kind: sourceCommit, ref: hash})
				default:
					w.dialogOpen = false
					w.setSource(source{kind: sourceBranch, ref: v})
				}
			})
		})
	}
	ui.Modal(c, &w.dialogOpen, func() {
		ui.Column(c).Width(420).Gap(14).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(uiSize(16))
				ui.Text(c, desc).FontSize(uiSize(14)).TextColor(t.TextMuted)
			})
			ui.Field(c, label, func() {
				if ui.TextInput(c, &w.dialogValue).Placeholder(placeholder).Font(w.codeFont()).AutoFocus().Submitted() {
					open()
				}
			}).Error(w.dialogErr)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					w.dialogOpen = false
				}
				label := locales.DialogOpen()
				if w.dialogBusy {
					label = locales.DialogOpening()
				}
				if ui.PrimaryButton(c, label).Disabled(w.dialogBusy).Clicked() {
					open()
				}
			})
		})
	})
	if !w.dialogOpen {
		w.dialog = dialogNone
	}
}

// shortcutsHelp lists the keyboard shortcuts.
func (w *window) shortcutsHelp(c *ui.Context) {
	t := c.Theme()
	groups := []struct {
		title string
		keys  [][2]string
	}{
		{locales.ShortcutsNavigation(), [][2]string{{locales.KeyCommandBar(), "⌘K"}, {locales.FilterFiles(), "⌘P"}, {locales.KeyShowFiles(), "⌘3"}, {locales.KeyNextHunk(), "J"}, {locales.KeyPreviousHunk(), "K"},
			{locales.KeyToggleSidebar(), "⌘⇧B"}, {locales.KeyToggleWordWrap(), "⌥Z"}, {locales.OpenInEditorTip(), "⌘⇧O"}, {locales.KeyRefreshChanges(), "⌘R"}}},
		{locales.ShortcutsSearch(), [][2]string{{locales.FindInDiffs(), "⌘F"}, {locales.KeyNextMatch(), "↩"}, {locales.KeyPreviousMatch(), "⇧↩"}, {locales.KeyCloseSearch(), "Esc"}}},
		{locales.ShortcutsCode(), [][2]string{{locales.KeyBiggerText(), "⌘+"}, {locales.KeySmallerText(), "⌘-"}, {locales.KeyActualSize(), "⌘0"}}},
	}
	ui.Modal(c, &w.help, func() {
		ui.Column(c).Width(620).Gap(16).Children(func() {
			ui.Row(c).Children(func() {
				ui.Text(c, locales.MenuKeyboardShortcuts()).FontSize(uiSize(15)).Grow(1)
				if ui.Button(c, locales.SettingsDone()).Clicked() {
					w.help = false
				}
			})
			ui.Grid(c).Columns(2).GapX(28).GapY(14).Children(func() {
				for _, g := range groups {
					ui.Column(c).Gap(4).Children(func() {
						ui.Text(c, strings.ToUpper(g.title)).FontSize(uiSize(12)).TextColor(t.TextMuted)
						for _, k := range g.keys {
							ui.Row(c).MinHeight(26).Children(func() {
								ui.Text(c, k[0]).FontSize(uiSize(14)).Grow(1)
								ui.Text(c, k[1]).FontSize(uiSize(12)).Padding(2, 6).Radius(5).Background(paletteFor(t).pill)
							})
						}
					})
				}
			})
		})
	})
}
