package app

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"time"

	"github.com/easyx-dev/godiff/internal/cli"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"
)

var (
	welcomeMu  sync.Mutex
	welcomeWin *mygo.Window
	// launched is set once the windows of the launch are open.
	launched atomic.Bool
)

// noWindows reports whether no window is open.
func noWindows() bool {
	framesMu.Lock()
	n := len(frames)
	framesMu.Unlock()
	welcomeMu.Lock()
	defer welcomeMu.Unlock()
	return n == 0 && (welcomeWin == nil || welcomeWin.IsDestroyed())
}

// showWelcome shows the window that opens a repository, with why none
// was.
func showWelcome(err error) {
	welcomeMu.Lock()
	defer welcomeMu.Unlock()
	if welcomeWin != nil && !welcomeWin.IsDestroyed() {
		welcomeWin.Show()
		welcomeWin.Focus()
		return
	}
	v := &welcome{err: err}
	welcomeWin = mygo.NewWindow(mygo.WindowOptions{
		Title:         "Godiff",
		Width:         640,
		Height:        420,
		MinWidth:      480,
		MinHeight:     320,
		TitleBarStyle: mygo.TitleBarHiddenInset,
		Content:       ui.View(v.view),
	})
	setWindowIcon(welcomeWin)
}

func closeWelcome() {
	welcomeMu.Lock()
	defer welcomeMu.Unlock()
	if welcomeWin != nil && !welcomeWin.IsDestroyed() {
		welcomeWin.Close()
	}
	welcomeWin = nil
}

// open opens a window for a command line, or the welcome window when it
// names no repository.
func open(req request, fromUser bool) {
	if !fromUser {
		// Started from Finder or the Dock: the windows and tabs of last
		// time, or the repository of last time.
		if restoreWorkspace() {
			return
		}
		if recent := state.Recent(); len(recent) > 0 && openProject(recent[0], source{}) == nil {
			return
		}
	}
	if req.file != "" {
		if err := openFileProject(req.file); err != nil {
			showWelcome(err)
		}
		return
	}
	if err := openProject(req.dir, req.src); err != nil {
		showWelcome(err)
	}
}

// restoreWorkspace opens the windows and their tabs of the last run, and
// reports whether there were any.
func restoreWorkspace() bool {
	tabs, currents, active := state.Workspace()
	if len(tabs) == 0 {
		return false
	}
	used := make([]*frame, len(tabs))
	opened := false
	for i, roots := range tabs {
		f := newFrame()
		count := 0
		for _, root := range roots {
			if openProjectTo(f, root, source{}) != nil {
				continue
			}
			opened = true
			count++
		}
		if count == 0 {
			f.win.Close()
			continue
		}
		used[i] = f
	}
	if !opened {
		return false
	}
	for i, f := range used {
		if f == nil || i >= len(currents) {
			continue
		}
		cur := currents[i]
		if f.win == nil {
			f.switchTab(cur)
		} else {
			f.win.Update(func() { f.switchTab(cur) })
		}
	}
	if active >= 0 && active < len(used) && used[active] != nil {
		used[active].show()
	}
	return true
}

// Main runs the application: a diff viewer window per repository, from the
// command line or the one opened last, and the app menu around them.
func Main() {
	wd, _ := os.Getwd()
	args, dir := cli.TakeCwd(os.Args[1:], wd)
	req, err := parseArgs(args, dir)
	if err == errHelp {
		fmt.Print(usage)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "godiff:", err)
		os.Exit(2)
	}
	// The command line names a repository, unless the app was started from
	// Finder or the Dock, in /, or by `mygo dev`, in its project.
	fromUser := len(args) > 0 || dir != wd || (wd != "/" && wd != "" && os.Getenv("MYGO_ENV") != "development")

	name := "Godiff"
	if n := os.Getenv("GODIFF_NAME"); n != "" {
		// Another name runs apart from the installed app, for testing.
		name = n
	}
	mygo.App.SetName(name)
	// The update window, which the menu offers: the app checks for a new
	// version in the background and installs it when asked.
	mygo.Use(native.Plugin)
	if !mygo.App.RequestSingleInstanceLock() {
		return // the running instance opens the window
	}
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if len(args) > 0 {
			args = args[1:]
		}
		args, workingDir = cli.TakeCwd(args, workingDir)
		req, err := parseArgs(args, workingDir)
		if err != nil {
			go mygo.Dialog.Error("Godiff", err.Error())
			return
		}
		go open(req, true)
	})
	mygo.App.OnOpenFile(func(path string) {
		// A file opened from the file manager or the command line: its
		// repository, with the file in the Files tab.
		req, err := parseArgs([]string{path}, "/")
		if err != nil {
			go mygo.Dialog.Error("Godiff", err.Error())
			return
		}
		go open(req, true)
	})
	state.Open() // before the menu, which lists the recent repositories
	mygo.App.OnQuit(func() { state.Flush() })
	applyTheme(cfg.Get())
	mygo.App.SetMenu(buildMenu())
	// The menu names the available version once a check finds one.
	updater.OnChange(func() { mygo.App.SetMenu(buildMenu()) })
	cfg.OnChange(func(s Settings) {
		mygo.RunOnMain(func() {
			syncMenu(s)
			applyTheme(s)
			applyLanguage(s)
		})
	})
	mygo.App.OnLocaleChanged(func(string) {
		// Menus the app labelled say the language it now shows.
		mygo.RunOnMain(func() { mygo.App.SetMenu(buildMenu()) })
	})
	mygo.App.OnWindowAllClosed(func() {
		if runtime.GOOS != "darwin" {
			mygo.App.Quit()
		}
	})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		// A click on the Dock icon with no window open opens the last
		// repository; the activation of the launch itself does not.
		if !hasVisibleWindows && launched.Load() && noWindows() {
			go open(request{dir: wd}, false)
		}
	})
	if path := os.Getenv("GODIFF_CPUPROFILE"); path != "" {
		// The whole session, written as the app quits.
		if f, err := os.Create(path); err == nil {
			pprof.StartCPUProfile(f)
			mygo.App.OnQuit(func() {
				pprof.StopCPUProfile()
				f.Close()
			})
		}
	}
	if path := os.Getenv("GODIFF_STARTUP_PROFILE"); path != "" {
		// The first seconds, which draw the window for the first time.
		if f, err := os.Create(path); err == nil {
			pprof.StartCPUProfile(f)
			go func() {
				time.Sleep(3 * time.Second)
				pprof.StopCPUProfile()
				f.Close()
			}()
		}
	}
	mygo.App.WhenReady(func() {
		if debugFrames {
			go watchMainThread()
		}
		// The Dock shows the icon of a bundle, or the terminal's under go
		// run and mygo dev: give it the app's.
		if runtime.GOOS == "darwin" {
			setDockIcon()
		}
		// The app shows its language, before its first window opens.
		applyLanguage(cfg.Get())
		cfg.Watch()
		go func() {
			open(req, fromUser)
			launched.Store(true)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
