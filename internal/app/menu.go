package app

import (
	"runtime"

	"github.com/easyx-dev/godiff/internal/cli"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// focused returns the project shown in the frame of the window with the
// focus, nil for none.
func focused(win *mygo.Window) *window {
	framesMu.Lock()
	defer framesMu.Unlock()
	for _, f := range frames {
		if f.win == win {
			return f.currentProject()
		}
	}
	return nil
}

// inWindow returns a menu item's action on the focused review window.
func inWindow(fn func(w *window)) func(*mygo.MenuItem, *mygo.Window) {
	return func(_ *mygo.MenuItem, win *mygo.Window) {
		if w := focused(win); w != nil {
			w.win.Update(func() { fn(w) })
		}
	}
}

var appMenu *mygo.Menu

// updateMenuItem is App → Check for Updates, naming the version a check
// found when one is available.
func updateMenuItem() *mygo.MenuItem {
	label := locales.MenuCheckForUpdates()
	if v := updater.AvailableVersion(); v != "" {
		label = locales.MenuUpdateAvailable() + " " + v
	}
	return &mygo.MenuItem{
		Label: label,
		Click: func(*mygo.MenuItem, *mygo.Window) { updater.CheckForUpdates() },
	}
}

// buildMenu makes the menu bar.
func buildMenu() *mygo.Menu {
	s := cfg.Get()
	setTheme := func(theme string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { cfg.Update(func(s *Settings) { s.Theme = theme }) }
	}
	appMenu = mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Label: locales.AboutTitle(), Click: func(*mygo.MenuItem, *mygo.Window) { showAbout() }},
			updateMenuItem(),
			mygo.Separator(),
			{Label: locales.AppSettings(), Accelerator: "CmdOrCtrl+,", Click: inWindow(func(w *window) { w.openSettings() })},
			{Label: locales.AppConfigFile(), Click: func(*mygo.MenuItem, *mygo.Window) { openConfig() }},
			{Label: locales.AppInstallCLI(), Hidden: runtime.GOOS == "windows", Click: func(*mygo.MenuItem, *mygo.Window) { cli.Install() }},
			{Label: locales.AppFileAssociations(), Hidden: runtime.GOOS != "darwin", Click: func(*mygo.MenuItem, *mygo.Window) { showFileAssociations() }},
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: locales.MenuFile(), Submenu: []*mygo.MenuItem{
			{Label: locales.FileOpenFolder(), Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { openFolder() }},
			{Label: locales.TabNew(), Accelerator: "CmdOrCtrl+T", Click: func(*mygo.MenuItem, *mygo.Window) { openFolder() }},
			{Label: locales.FileOpenRecent(), Submenu: recentMenuItems()},
			{Label: locales.FileOpenCommit(), Accelerator: "CmdOrCtrl+Shift+C", Click: inWindow(func(w *window) { w.openDialog(dialogCommit) })},
			{Label: locales.FileOpenBranch(), Click: inWindow(func(w *window) { w.openDialog(dialogBranch) })},
			mygo.Separator(),
			{Label: locales.FileCommit(), Accelerator: "CmdOrCtrl+Shift+Enter", Click: inWindow(func(w *window) {
				if w.source.kind == sourceWorkingTree && !w.commitOpen && len(w.files) > 0 {
					w.toggleCommit()
				}
			})},
			mygo.Separator(),
			{Label: locales.FileOpenInEditor(), Accelerator: "CmdOrCtrl+Shift+O", Click: inWindow(func(w *window) { w.openCurrent() })},
			mygo.Separator(),
			{Label: locales.TabClose(), Accelerator: "CmdOrCtrl+W", Click: inWindow(func(w *window) { w.frame.closeCurrent() })},
			{Label: locales.TabCloseWindow(), Accelerator: "CmdOrCtrl+Shift+W", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if win != nil {
					win.Close()
				}
			}},
		}},
		{Label: locales.MenuEdit(), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo},
			{Role: mygo.RoleRedo},
			mygo.Separator(),
			{Role: mygo.RoleCut},
			{Role: mygo.RoleCopy},
			{Role: mygo.RolePaste},
			{Role: mygo.RoleSelectAll},
			mygo.Separator(),
			{Label: locales.EditFindInDiffs(), Accelerator: "CmdOrCtrl+F", Click: inWindow(func(w *window) {
				// The Files tab reads one file: ⌘F finds in it.
				if w.tab == 2 {
					w.fileFind()
					return
				}
				w.finding = true
				w.findingV.Set(true)
			})},
			{Label: locales.EditFilterFiles(), Accelerator: "CmdOrCtrl+P", Click: inWindow(func(w *window) { w.focusFilter() })},
		}},
		{Label: locales.MenuView(), Submenu: []*mygo.MenuItem{
			{Label: locales.ViewCommandBar(), Accelerator: "CmdOrCtrl+K", Click: inWindow(func(w *window) { w.paletteOpenAt(!w.paletteOpenV.Peek()) })},
			{Label: locales.ViewToggleSidebar(), Accelerator: "CmdOrCtrl+Shift+B", Click: inWindow(func(w *window) { w.toggleSidebar() })},
			{Label: locales.ViewChanges(), Accelerator: "CmdOrCtrl+1", Click: inWindow(func(w *window) { w.setTab(0); w.setSidebarShown(true) })},
			{Label: locales.ViewHistory(), Accelerator: "CmdOrCtrl+2", Click: inWindow(func(w *window) { w.setTab(1); w.setSidebarShown(true) })},
			{Label: locales.ViewFiles(), Accelerator: "CmdOrCtrl+3", Click: inWindow(func(w *window) { w.setTab(2); w.setSidebarShown(true) })},
			mygo.Separator(),
			{Label: locales.ViewGroupFiles(), Submenu: []*mygo.MenuItem{
				{Label: locales.GroupNotAtAll(), Click: inWindow(func(w *window) { w.setGrouping(groupNone) })},
				{Label: locales.GroupByKind(), Click: inWindow(func(w *window) { w.setGrouping(groupKind) })},
			}},
			mygo.Separator(),
			{Label: locales.ViewDiff(), Submenu: []*mygo.MenuItem{
				{ID: "split", Label: locales.DiffSplit(), Type: mygo.MenuItemRadio, Checked: s.DiffStyle == "split", Click: func(*mygo.MenuItem, *mygo.Window) {
					cfg.Update(func(s *Settings) { s.DiffStyle = "split" })
				}},
				{ID: "unified", Label: locales.DiffUnified(), Type: mygo.MenuItemRadio, Checked: s.DiffStyle == "unified", Click: func(*mygo.MenuItem, *mygo.Window) {
					cfg.Update(func(s *Settings) { s.DiffStyle = "unified" })
				}},
				mygo.Separator(),
				{ID: "wrap", Label: locales.DiffWordWrap(), Type: mygo.MenuItemCheckbox, Checked: s.WordWrap, Click: func(*mygo.MenuItem, *mygo.Window) { toggleWrap() }},
				{ID: "whitespace", Label: locales.DiffShowWhitespace(), Type: mygo.MenuItemCheckbox, Checked: s.ShowWhitespace, Click: func(*mygo.MenuItem, *mygo.Window) {
					cfg.Update(func(s *Settings) { s.ShowWhitespace = !s.ShowWhitespace })
				}},
				mygo.Separator(),
				{Label: locales.DiffCollapseAll(), Click: inWindow(func(w *window) { w.setAllCollapsed(true) })},
				{Label: locales.DiffExpandAll(), Click: inWindow(func(w *window) { w.setAllCollapsed(false) })},
			}},
			{Label: locales.FontSize(), Submenu: []*mygo.MenuItem{
				{Label: locales.FontBigger(), Accelerator: "CmdOrCtrl+=", Click: func(*mygo.MenuItem, *mygo.Window) { changeFontSize(1) }},
				{Label: locales.FontSmaller(), Accelerator: "CmdOrCtrl+-", Click: func(*mygo.MenuItem, *mygo.Window) { changeFontSize(-1) }},
				{Label: locales.FontActualSize(), Accelerator: "CmdOrCtrl+0", Click: func(*mygo.MenuItem, *mygo.Window) { changeFontSize(0) }},
			}},
			{Label: locales.ThemeName(), Submenu: []*mygo.MenuItem{
				{ID: "theme-system", Label: locales.ThemeSystem(), Type: mygo.MenuItemRadio, Checked: s.Theme == "system", Click: setTheme("system")},
				{ID: "theme-light", Label: locales.ThemeLight(), Type: mygo.MenuItemRadio, Checked: s.Theme == "light", Click: setTheme("light")},
				{ID: "theme-dark", Label: locales.ThemeDark(), Type: mygo.MenuItemRadio, Checked: s.Theme == "dark", Click: setTheme("dark")},
			}},
			mygo.Separator(),
			{Label: locales.TabNext(), Accelerator: "Ctrl+Tab", Click: inWindow(func(w *window) { w.frame.cycleTab(1) })},
			{Label: locales.TabPrevious(), Accelerator: "Ctrl+Shift+Tab", Click: inWindow(func(w *window) { w.frame.cycleTab(-1) })},
			mygo.Separator(),
			{Label: locales.ViewRefreshChanges(), Accelerator: "CmdOrCtrl+R", Click: inWindow(func(w *window) { w.refresh() })},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
		{Role: mygo.RoleHelp, Submenu: []*mygo.MenuItem{
			{Label: locales.MenuKeyboardShortcuts(), Click: inWindow(func(w *window) { w.setHelp(true) })},
		}},
	})
	return appMenu
}

// syncMenu shows the settings in the menu's check marks.
func syncMenu(s Settings) {
	if appMenu == nil {
		return
	}
	set := func(id string, on bool) {
		if it := appMenu.ItemByID(id); it != nil {
			it.SetChecked(on)
		}
	}
	set("split", s.DiffStyle == "split")
	set("unified", s.DiffStyle == "unified")
	set("wrap", s.WordWrap)
	set("whitespace", s.ShowWhitespace)
	set("theme-system", s.Theme == "system")
	set("theme-light", s.Theme == "light")
	set("theme-dark", s.Theme == "dark")
}

// applyTheme follows the theme of the settings.
func applyTheme(s Settings) {
	switch s.Theme {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// applyLanguage shows the language of the settings, or the user's own.
func applyLanguage(s Settings) {
	switch s.Language {
	case langEn:
		mygo.App.SetLocale("en")
	case langAuto:
		mygo.App.SetLocale("")
	default:
		mygo.App.SetLocale("zh-Hans")
	}
}

// openFolder asks for a repository and opens it.
func openFolder() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.OpenRepositoryTitle(), Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		if err := openProject(paths[0], source{kind: sourceWorkingTree}); err != nil {
			mygo.Dialog.Error(locales.ErrOpenFolder(), errorText(err))
			return
		}
		closeWelcome()
	}()
}

// recentMenuItems open the repositories opened lately, as File → Open
// Recent.
func recentMenuItems() []*mygo.MenuItem {
	var items []*mygo.MenuItem
	for _, root := range state.Recent() {
		items = append(items, &mygo.MenuItem{Label: abbreviateHome(root), ToolTip: root, Click: func(*mygo.MenuItem, *mygo.Window) {
			go openRecent(root)
		}})
	}
	if len(items) > 0 {
		items = append(items, mygo.Separator())
	}
	return append(items, &mygo.MenuItem{Label: locales.RecentClearMenu(), Disabled: len(items) == 0, Click: func(*mygo.MenuItem, *mygo.Window) {
		state.ClearRecent()
		mygo.App.SetMenu(buildMenu())
	}})
}

// openRecent opens a repository of File → Open Recent.
func openRecent(root string) {
	if err := openProject(root, source{kind: sourceWorkingTree}); err != nil {
		mygo.Dialog.Error(locales.ErrOpenRepository(abbreviateHome(root)), errorText(err))
		return
	}
	closeWelcome()
}

// noteRecent puts a repository first in File → Open Recent.
func noteRecent(root string) {
	if state.AddRecent(root) {
		mygo.RunOnMain(func() { mygo.App.SetMenu(buildMenu()) })
	}
}
