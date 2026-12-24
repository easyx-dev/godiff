package app

import (
	"log"
	"os"
	"runtime/pprof"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// captureOnce takes the capture of the launch, once, however many projects
// open.
var captureOnce sync.Once

// captureIfAsked writes a PNG of the window to $GODIFF_CAPTURE once it has
// loaded, then quits: for checking how the app looks from scripts.
func (w *window) captureIfAsked() {
	path := os.Getenv("GODIFF_CAPTURE")
	if path == "" {
		return
	}
	captureOnce.Do(func() {
		go capture(w, path)
	})
}

func capture(w *window, path string) {
	time.Sleep(2500 * time.Millisecond)
	// A load can take its time, as the files' contents are read.
	w.waitFor(time.Minute, func() bool { return !w.loading })
	if setup := os.Getenv("GODIFF_CAPTURE_SETUP"); setup != "" {
		var prof *os.File
		if path := os.Getenv("GODIFF_CPUPROFILE"); path != "" {
			prof, _ = os.Create(path)
			pprof.StartCPUProfile(prof)
		}
		// A commit resolves here, off the main thread, as a click on the
		// history has it at hand.
		if ref, ok := strings.CutPrefix(setup, "commit:"); ok {
			if hash, err := w.repo.Resolve(ref); err == nil {
				setup = "commit:" + hash
			}
		}
		w.win.Update(func() { w.debugSetup(setup) })
		time.Sleep(1200 * time.Millisecond)
		if prof != nil {
			pprof.StopCPUProfile()
			prof.Close()
		}
	}
	png, err := w.win.CapturePage()
	if err != nil {
		log.Println("capture:", err)
	} else if err := os.WriteFile(path, png, 0o644); err != nil {
		log.Println("capture:", err)
	}
	mygo.App.Quit()
}

// debugSetup puts the window in a state to capture.
func (w *window) debugSetup(setup string) {
	if hash, ok := strings.CutPrefix(setup, "commit:"); ok {
		w.setSource(source{kind: sourceCommit, ref: hash})
		return
	}
	// The Files tab on a file of the repository: its preview or its source,
	// as ⟨file:README.md⟩.
	if path, ok := strings.CutPrefix(setup, "file:"); ok {
		w.setTab(2)
		w.setSidebarShown(true)
		w.openFile(path)
		return
	}
	switch setup {
	case "unified":
		s := w.settings
		s.DiffStyle = "unified"
		w.applySettings(s)
	case "history":
		w.setTab(1)
	case "files":
		w.setTab(2)
		w.setSidebarShown(true)
	case "commit":
		w.toggleCommit()
	case "palette":
		w.paletteOpenAt(true)
	case "find":
		w.finding = true
		w.findingV.Set(true)
		w.query = "grip"
		w.queryV.Set("grip")
	case "wrap":
		s := w.settings
		s.WordWrap = true
		w.applySettings(s)
	}
}

// waitFor waits until a condition of the window holds, or a while.
func (w *window) waitFor(limit time.Duration, done func() bool) {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		var ok bool
		mygo.RunOnMain(func() { ok = done() })
		if ok {
			return
		}
	}
}
