package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/editor"
	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/internal/highlight"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// sourceKind is what a window reviews.
type sourceKind uint8

const (
	sourceWorkingTree sourceKind = iota // uncommitted changes
	sourceCommit                        // a commit, against its first parent
	sourceBranch                        // the work tree since it branched from a branch
)

type source struct {
	kind sourceKind
	ref  string // the commit, or the branch
}

// historyPage is how many commits the History tab loads at a time: git
// lists hundreds in a few milliseconds, and the list builds only the rows
// in view.
const historyPage = 200

// session is what a source remembers while the window shows another: the
// files viewed.
type session struct {
	viewed map[string]string
}

// mainState is what the main area of the review shows.
type mainState uint8

const (
	mainFiles    mainState = iota // the Files tab's viewer
	mainCommit                    // the commit view
	mainError                     // the changes could not be read
	mainThinking                  // the load takes long
	mainWaiting                   // loading, nothing to show yet
	mainEmpty                     // nothing to review
	mainDiff                      // the review's rows
)

// window is the review of one project, shown as a tab of a frame.
//
// The fields hold the model: what the handlers and the loads change. The
// signals next to them are what the views follow; where a field has a
// signal beside it of the same name and a V suffix, a change goes through
// the field's write method, which sets the signal too. Rows and the
// other lists are published by their publish methods, after the fields
// they are built from changed.
type window struct {
	// win is the native window of the frame, shared with its other
	// projects; nil in tests, which have no window.
	win   *mygo.Window
	frame *frame
	// stop ends the watch of the work tree, closed as the project closes.
	stop   chan struct{}
	repo   *git.Repo
	launch source // what the project was opened on
	source source
	// subRepos are the repositories of the submodules read, by path; a nil
	// is a submodule that is not checked out.
	subRepos   map[string]*git.Repo
	subReposMu sync.Mutex
	settings   Settings

	branch     string
	files      []*fileState
	commit     *git.Commit // the commit reviewed, for sourceCommit
	base       string      // the merge base, for sourceBranch
	loading    bool
	loadedOnce bool
	loadErr    error
	gen        int // counts loads, to drop the results of older ones
	genA       atomic.Int64
	// loadStart is when the load started.
	loadStart time.Time
	viewed    map[string]string

	// The sidebar.
	sidebarShown bool
	sidebarWidth float32
	tab          int // 0 changes, 1 history, 2 files
	filter       string
	// focusHistory asks the history list to take the focus as it is made.
	focusHistory bool
	closedDirs   map[string]bool
	treeItems    map[string]*treeNode
	treeRoots    []string
	treeSel      string // the key of the row chosen
	history      []git.Commit
	historyLimit int
	historyMore  bool
	historySel   string // the key of the history row chosen: "local" or a hash
	commitTimes  map[string]commitTime
	// historyFilter filters the History tab, apart from the files'.
	historyFilter  string
	historyLoading bool
	// reloaded are the files that changed in the last refresh.
	reloaded  map[string]bool
	dragWidth float32

	// The diff surface.
	rows    []row
	rev     uint32 // counts publishes of the rows, so that rows show anew
	hscroll map[string]*ui.Signal[float32]
	// hoverFile is the file whose lines the pointer is over, for the
	// surface's horizontal scrolling; set as the pointer moves.
	hoverFile  *fileState
	revealedAt time.Time
	charW      float32
	charKey    string
	// The hunk chosen with j and k.
	selFile, selHunk int
	// focusList asks the review's list to take the focus as it is made.
	focusList bool
	// switchedAt is when the source last changed, for GODIFF_DEBUG.
	switchedAt time.Time
	// hold keeps the background work of tests in held, to run frames
	// while it waits.
	hold bool
	held []func()

	// The Files tab: the files of the work tree, the viewer, and the
	// changes by path, for the tree's status letters.
	browse browseState
	byPath map[string]*fileState

	// Find in diffs, its field in the toolbar.
	finding     bool
	query       string
	matches     []match
	match       int
	matchesFor  string
	fileMatches map[int]bool

	// What the other sources remember, kept while the window shows one.
	sessions map[source]*session

	// The groups of the files: by kind.
	groupPref groupMode
	groups    []fileGroup

	// Committing.
	commitOpen     bool
	subject        string
	body           string
	commitPaths    map[string]bool
	commitBusy     bool
	commitErr      string
	commitOutput   string
	commitDone     string // the hash committed
	committedFiles int

	// The command bar.
	paletteOpen  bool
	paletteQuery string
	paletteRow   int

	// The dialog opening a commit or a branch.
	dialog      dialogKind
	dialogOpen  bool
	dialogValue string
	dialogErr   string
	dialogBusy  bool

	// signature is the work tree as of the last load; watch compares it to
	// notice edits made outside the app.
	signature string
	// place is where the surface stood before the last reload, which
	// restores it where the rows around it changed.
	place *place
	help  bool

	// The settings page, and what its inputs hold while it shows.
	settingsOpen    bool
	settingsFont    string // the code font family chosen, or fontDefault
	settingsSize    float64
	settingsLine    float64
	settingsLang    string // the language chosen, or languageAuto
	settingsWrap    bool
	settingsSpace   bool
	settingsFonts   []string
	settingsUIFont  string // the interface's font family, or fontSystem
	settingsUISize  float64
	settingsUIFonts []string

	// The signals the views follow, one per thing the view shows.
	tabV            *ui.Signal[int]
	sidebarShownV   *ui.Signal[bool]
	sidebarWidthV   *ui.Signal[float32]
	filterV         *ui.Signal[string]
	filterFocusV    *ui.Signal[bool]
	treeRowsV       *ui.Signal[[]treeRow]
	treeSelV        *ui.Signal[string]
	historyV        *ui.Signal[[]historyEntry]
	historySelV     *ui.Signal[string]
	historyMoreV    *ui.Signal[bool]
	filterHistoryV  *ui.Signal[string]
	branchV         *ui.Signal[string]
	sourceV         *ui.Signal[source]
	filesV          *ui.Signal[[]*fileState]
	commitV         *ui.Signal[*git.Commit]
	loadingV        *ui.Signal[bool]
	loadErrV        *ui.Signal[error]
	rowsV           *ui.Signal[[]row]
	selFileV        *ui.Signal[int]
	selHunkV        *ui.Signal[int]
	currentV        *ui.Signal[int]
	current         int
	findingV        *ui.Signal[bool]
	queryV          *ui.Signal[string]
	matchesV        *ui.Signal[[]match]
	matchV          *ui.Signal[int]
	thinkingV       *ui.Signal[bool]
	mainV           *ui.Memo[mainState]
	commitOpenV     *ui.Signal[bool]
	subjectV        *ui.Signal[string]
	bodyV           *ui.Signal[string]
	commitBusyV     *ui.Signal[bool]
	commitErrV      *ui.Signal[string]
	commitOutputV   *ui.Signal[string]
	commitDoneV     *ui.Signal[string]
	committedFilesV *ui.Signal[int]
	commitPathsV    *ui.Signal[map[string]bool]
	commitFilesV    *ui.Signal[[]commitFileItem]
	groupingV       *ui.Signal[groupMode]
	scopeV          *ui.Signal[[]scopeItem]
	paletteOpenV    *ui.Signal[bool]
	paletteQueryV   *ui.Signal[string]
	paletteRowV     *ui.Signal[int]
	paletteCmdsV    *ui.Signal[[]paletteItem]
	dialogV         *ui.Signal[dialogKind]
	dialogOpenV     *ui.Signal[bool]
	dialogValueV    *ui.Signal[string]
	dialogErrV      *ui.Signal[string]
	dialogBusyV     *ui.Signal[bool]
	helpV           *ui.Signal[bool]
	settingsOpenV   *ui.Signal[bool]
	settingsFontV   *ui.Signal[string]
	settingsSizeV   *ui.Signal[float64]
	settingsLineV   *ui.Signal[float64]
	settingsLangV   *ui.Signal[string]
	settingsWrapV   *ui.Signal[bool]
	settingsSpaceV  *ui.Signal[bool]
	settingsUIFontV *ui.Signal[string]
	settingsUISizeV *ui.Signal[float64]

	// The lists and scroll states the handlers act on.
	paletteList       *ui.ListElement[paletteItem, int]
	diffListEl        *ui.ListElement[row, rowKey]
	diffScroll        *ui.ScrollState
	treeList          *ui.ListElement[treeRow, string]
	treeScroll        *ui.ScrollState
	historyList       *ui.ListElement[historyEntry, string]
	historyScroll     *ui.ScrollState
	sideFilter        *ui.TextInputElement
	sideFilterHistory *ui.TextInputElement
}

// newWindow makes the state of a window reviewing a source of a
// repository.
func newWindow(repo *git.Repo, src source) *window {
	width, shown := state.Layout()
	w := &window{
		repo:            repo,
		launch:          src,
		source:          src,
		settings:        cfg.Get(),
		sidebarShown:    shown,
		sidebarWidth:    width,
		historyLimit:    historyPage,
		viewed:          state.Viewed(viewedKey(repo.Root, src)),
		closedDirs:      map[string]bool{},
		commitTimes:     map[string]commitTime{},
		reloaded:        map[string]bool{},
		fileMatches:     map[int]bool{},
		byPath:          map[string]*fileState{},
		selFile:         -1,
		selHunk:         -1,
		tabV:            ui.NewSignal(0),
		sidebarShownV:   ui.NewSignal(shown),
		sidebarWidthV:   ui.NewSignal(width),
		filterV:         ui.NewSignal(""),
		filterFocusV:    ui.NewSignal(false),
		treeRowsV:       ui.NewSignalFunc([]treeRow(nil), nil),
		treeSelV:        ui.NewSignal(""),
		historyV:        ui.NewSignalFunc([]historyEntry(nil), nil),
		historySelV:     ui.NewSignal(""),
		historyMoreV:    ui.NewSignal(false),
		filterHistoryV:  ui.NewSignal(""),
		branchV:         ui.NewSignal(""),
		sourceV:         ui.NewSignal(src),
		filesV:          ui.NewSignalFunc([]*fileState(nil), nil),
		commitV:         ui.NewSignal[*git.Commit](nil),
		loadingV:        ui.NewSignal(false),
		loadErrV:        ui.NewSignal[error](nil),
		rowsV:           ui.NewSignalFunc([]row(nil), nil),
		selFileV:        ui.NewSignal(-1),
		selHunkV:        ui.NewSignal(-1),
		currentV:        ui.NewSignal(0),
		findingV:        ui.NewSignal(false),
		queryV:          ui.NewSignal(""),
		matchesV:        ui.NewSignalFunc([]match(nil), nil),
		matchV:          ui.NewSignal(0),
		thinkingV:       ui.NewSignal(false),
		commitOpenV:     ui.NewSignal(false),
		subjectV:        ui.NewSignal(""),
		bodyV:           ui.NewSignal(""),
		commitBusyV:     ui.NewSignal(false),
		commitErrV:      ui.NewSignal(""),
		commitOutputV:   ui.NewSignal(""),
		commitDoneV:     ui.NewSignal(""),
		committedFilesV: ui.NewSignal(0),
		commitPathsV:    ui.NewSignalFunc(map[string]bool{}, nil),
		commitFilesV:    ui.NewSignalFunc([]commitFileItem(nil), nil),
		groupingV:       ui.NewSignal(groupNone),
		scopeV:          ui.NewSignalFunc([]scopeItem(nil), nil),
		paletteOpenV:    ui.NewSignal(false),
		paletteQueryV:   ui.NewSignal(""),
		paletteRowV:     ui.NewSignal(0),
		paletteCmdsV:    ui.NewSignalFunc([]paletteItem(nil), nil),
		dialogV:         ui.NewSignal(dialogNone),
		dialogOpenV:     ui.NewSignal(false),
		dialogValueV:    ui.NewSignal(""),
		dialogErrV:      ui.NewSignal(""),
		dialogBusyV:     ui.NewSignal(false),
		helpV:           ui.NewSignal(false),
		settingsOpenV:   ui.NewSignal(false),
		settingsFontV:   ui.NewSignal(""),
		settingsSizeV:   ui.NewSignal[float64](0),
		settingsLineV:   ui.NewSignal[float64](0),
		settingsLangV:   ui.NewSignal(""),
		settingsWrapV:   ui.NewSignal(false),
		settingsSpaceV:  ui.NewSignal(false),
		settingsUIFontV: ui.NewSignal(""),
		settingsUISizeV: ui.NewSignal[float64](0),
		browse: browseState{
			row:     -1,
			open:    map[string]bool{},
			dirs:    map[string][]browseEntry{},
			isDir:   map[string]bool{},
			ignored: map[string]bool{},
		},
		diffScroll:    ui.NewScrollState(),
		treeScroll:    ui.NewScrollState(),
		historyScroll: ui.NewScrollState(),
	}
	w.dragWidth = w.sidebarWidth
	w.hscroll = map[string]*ui.Signal[float32]{}
	w.browse.init()
	return w
}

// hscrollAt returns the horizontal scroll signal of a file's rows.
func (w *window) hscrollAt(path string) *ui.Signal[float32] {
	if v, ok := w.hscroll[path]; ok {
		return v
	}
	v := ui.NewSignal[float32](0)
	w.hscroll[path] = v
	return v
}

// windowTitle is "<repository>[/<source>] · Godiff".
func windowTitle(root string, src source) string {
	name := filepath.Base(root)
	switch src.kind {
	case sourceCommit:
		name += "/" + shortHash(src.ref)
	case sourceBranch:
		name += "/" + src.ref
	}
	return name + " · Godiff"
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

// applySettings takes settings changed in the file or the menus.
func (w *window) applySettings(s Settings) {
	old := w.settings
	w.settings = s
	settingsV.Set(s)
	if old.ShowWhitespace != s.ShowWhitespace {
		w.load()
	}
	if old.DiffStyle != s.DiffStyle || old.WordWrap != s.WordWrap || old.CodeFontSize != s.CodeFontSize ||
		old.CodeFontFamily != s.CodeFontFamily || old.CodeLineHeight != s.CodeLineHeight {
		w.charKey = ""
		w.publishRows()
		w.publishTree()
	}
}

// background runs fn on a goroutine of its own, or at once in tests,
// which have no window.
func (w *window) background(fn func()) {
	if w.win == nil {
		if w.hold {
			// Tests run frames while the work waits.
			w.held = append(w.held, fn)
			return
		}
		fn()
		return
	}
	go fn()
}

// update runs fn on the main thread, where signals are written.
func (w *window) update(fn func()) {
	if w.win == nil {
		fn()
		return
	}
	if debugFrames {
		inner := fn
		fn = func() {
			start := time.Now()
			inner()
			if d := time.Since(start); d > 2*time.Millisecond {
				log.Printf("slow update: %v", d)
			}
		}
	}
	w.win.Update(fn)
}

func (w *window) split() bool { return settingsV.Peek().DiffStyle != "unified" }

// splitFile reports whether a file shows side by side: files that are
// all new or all gone show in one column.
func (w *window) splitFile(f *fileState) bool {
	if !w.split() {
		return false
	}
	return !f.oneSided()
}

// setSource shows another source in the window: at once, with what is
// known of it, as the commit's message from the history; its changes come
// as they load.
func (w *window) setSource(src source) {
	if w.source == src {
		return
	}
	if debugFrames {
		w.switchedAt = time.Now()
		log.Printf("switch to %+v", src)
		go probeMainThread(time.Second)
	}
	w.toggleCommitOpen(false)
	w.switchTo(src)
	if src.kind == sourceCommit {
		for i := range w.history {
			if w.history[i].Hash == src.ref {
				c := w.history[i]
				w.commit = &c
				w.commitV.Set(&c)
			}
		}
	}
	w.load()
}

// switchTo makes a source the one shown, its review in place of the
// other's.
func (w *window) switchTo(src source) {
	// Each source keeps what was viewed of a commit.
	if w.sessions == nil {
		w.sessions = map[source]*session{}
	}
	w.sessions[w.source] = &session{viewed: w.viewed}
	w.viewed = nil
	if s := w.sessions[src]; s != nil {
		w.viewed = s.viewed
	}
	if w.viewed == nil {
		w.viewed = map[string]string{}
		if key := viewedKey(w.repo.Root, src); key != "" {
			w.viewed = state.Viewed(key)
		}
	}
	w.source = src
	w.sourceV.Set(src)
	w.files, w.rows, w.commit, w.groups = nil, nil, nil, nil
	w.byPath = map[string]*fileState{}
	w.publishFiles()
	// The tree refers to the files by their index: it goes with them.
	w.buildTree()
	w.loadErr = nil
	w.loadErrV.Set(nil)
	w.place = nil
	w.selFile, w.selHunk = -1, -1
	w.selFileV.Set(-1)
	w.selHunkV.Set(-1)
	w.finding = false
	w.findingV.Set(false)
	w.query = ""
	w.queryV.Set("")
	w.matchesFor = ""
	w.hscroll = map[string]*ui.Signal[float32]{}
	w.current = 0
	w.currentV.Set(0)
	w.publishRows()
	w.publishTree()
	// The other source starts at its top, not where this one scrolled.
	w.diffScroll.ScrollTo(0, 0)
	if w.win != nil {
		w.win.SetTitle(windowTitle(w.repo.Root, src))
	}
}

// preloadBudget is how long after it starts a load may wait for the
// contents of the first files, to show them colored at once rather than
// as they come.
const preloadBudget = 80 * time.Millisecond

// load reads the changes of the source, the contents of the first files
// within preloadBudget, then the contents of the others.
func (w *window) load() {
	w.gen++
	gen := w.gen
	src := w.source
	opts := git.Options{ShowWhitespace: w.settings.ShowWhitespace}
	w.loading = true
	w.loadingV.Set(true)
	w.loadStart = time.Now()
	started := w.loadStart
	w.loadErr = nil
	w.loadErrV.Set(nil)
	w.genA.Store(int64(gen))
	// A submodule checked out since the window opened is read this time.
	w.subReposMu.Lock()
	for path, repo := range w.subRepos {
		if repo == nil {
			delete(w.subRepos, path)
		}
	}
	w.subReposMu.Unlock()
	// What is known already needs no git: the commit, from the history, and
	// the branch, which showing a commit does not change.
	known := w.commit
	if known != nil && known.Hash != src.ref {
		known = nil
	}
	branch := w.branch
	needBranch := src.kind != sourceCommit || branch == ""
	// Files unchanged since the last load keep their contents.
	loadedFiles := map[string]bool{}
	for _, f := range w.files {
		if f.loaded {
			loadedFiles[f.Path+"\x00"+f.Fingerprint] = true
		}
	}
	w.background(func() {
		var (
			files  []*diff.File
			commit = known
			base   string
			err    error
			wg     sync.WaitGroup
		)
		if needBranch {
			wg.Add(1)
			go func() {
				defer wg.Done()
				branch = w.repo.Branch()
			}()
		}
		sig := ""
		switch src.kind {
		case sourceWorkingTree:
			sig = w.repo.StatusSignature()
			files, err = w.repo.WorkingTree(opts)
		case sourceCommit:
			if commit == nil {
				var c git.Commit
				c, err = w.repo.CommitInfo(src.ref)
				commit = &c
			}
			if err == nil {
				files, err = w.repo.CommitDiff(*commit, opts)
			}
		case sourceBranch:
			sig = w.repo.StatusSignature()
			files, base, err = w.repo.Compare(src.ref, opts)
		}
		wg.Wait()
		// The revisions of the old and the new side; "" is the work tree.
		var oldRev, newRev string
		switch src.kind {
		case sourceWorkingTree:
			if w.repo.HasHead() {
				oldRev = "HEAD"
			}
		case sourceCommit:
			if commit != nil && len(commit.Parents) > 0 {
				oldRev = commit.Parents[0]
			}
			newRev = src.ref
		case sourceBranch:
			oldRev = base
		}
		if err == nil && !w.stale(gen) {
			countSubmodules(files)
		}
		var pre map[string]loaded
		if err == nil && !w.stale(gen) {
			var fresh []*diff.File
			for _, f := range files {
				if !loadedFiles[f.Path+"\x00"+f.Fingerprint] {
					fresh = append(fresh, f)
				}
			}
			if budget := preloadBudget - time.Since(started); budget > 0 {
				pre = w.preload(fresh, oldRev, newRev, budget)
			}
		}
		w.update(func() {
			if gen != w.gen {
				return
			}
			w.loading = false
			w.loadingV.Set(false)
			w.loadErr = err
			w.loadErrV.Set(err)
			w.branch = branch
			w.branchV.Set(branch)
			if err == nil {
				w.commit = commit
				w.commitV.Set(commit)
			}
			w.base = base
			if sig != "" {
				w.signature = sig
			}
			w.setFiles(files)
			for _, f := range w.files {
				if l, ok := pre[f.Path]; ok && !f.loaded {
					l.file = f
					l.apply()
				}
			}
			if !w.loadedOnce && len(files) == 0 && src.kind != sourceCommit {
				// Nothing to review: the history shows instead, and takes
				// the keys in place of the review.
				w.setTab(1)
				w.focusHistory = w.sidebarShown
			}
			w.loadedOnce = true
			w.publishRows()
			if err == nil {
				var rest []*fileState
				for _, f := range w.files {
					if !f.loaded {
						rest = append(rest, f)
					}
				}
				if len(rest) > 0 {
					w.background(func() { w.loadContents(gen, oldRev, newRev, rest) })
				}
			}
		})
	})
}

// preload reads and colors the contents of files, in order, until
// budget runs out: the files it did not finish load later, as they come.
func (w *window) preload(files []*diff.File, oldRev, newRev string, budget time.Duration) map[string]loaded {
	if len(files) == 0 {
		return nil
	}
	var set contentsSet
	defer set.close()
	defer boostGC()()
	results := make(chan loaded)
	var stop atomic.Bool
	go func() {
		defer close(results)
		for _, f := range files {
			if stop.Load() {
				return
			}
			l := w.read(&set, f, oldRev, newRev)
			l.finish()
			select {
			case results <- l:
			case <-time.After(budget):
				return // nobody waits anymore
			}
		}
	}()
	out := map[string]loaded{}
	deadline := time.NewTimer(budget)
	defer deadline.Stop()
	for {
		select {
		case l, ok := <-results:
			if !ok {
				return out
			}
			out[l.path] = l
		case <-deadline.C:
			stop.Store(true)
			return out
		}
	}
}

// setFiles shows newly read files, keeping what the user did to those
// that did not change.
func (w *window) setFiles(files []*diff.File) {
	prev := map[string]*fileState{}
	for _, f := range w.files {
		prev[f.Path] = f
	}
	// A refresh marks the files that changed since, opens them, and keeps
	// the place the surface stood in.
	refresh := len(prev) > 0
	if refresh {
		w.capturePlace()
	}
	w.reloaded = map[string]bool{}
	next := make([]*fileState, 0, len(files))
	for _, f := range files {
		fs := &fileState{File: f}
		switch p := prev[f.Path]; {
		case p != nil && p.Fingerprint == f.Fingerprint:
			fs.collapsed = p.collapsed
			fs.expanded = p.expanded
			// The contents stay until they load again.
			fs.oldLines, fs.newLines, fs.oldHL, fs.newHL = p.oldLines, p.newLines, p.oldHL, p.newHL
			fs.oldImage, fs.newImage, fs.oldSize, fs.newSize = p.oldImage, p.newImage, p.oldSize, p.newSize
			fs.loaded = p.loaded
		case refresh:
			w.reloaded[f.Path] = true
			// A submodule's note explains the files under it: it shows.
			fs.collapsed = !f.Submodule && (f.Generated || f.Directory)
		default:
			fs.collapsed = w.isViewed(fs) || !f.Submodule && (f.Generated || f.Directory)
		}
		next = append(next, fs)
	}
	w.files = next
	w.byPath = make(map[string]*fileState, len(next))
	for _, fs := range next {
		w.byPath[fs.Path] = fs
	}
	w.regroup()
}

// zeroHash reports whether git wrote a hash of zeroes: the side a
// submodule was added or removed on.
func zeroHash(s string) bool { return s != "" && strings.Trim(s, "0") == "" }

// countSubmodules gives a submodule's entry the counts of the changes of
// its own, which show as the files under it.
func countSubmodules(files []*diff.File) {
	entries := map[string]*diff.File{}
	for _, f := range files {
		if f.Submodule {
			entries[f.Path] = f
		}
	}
	if len(entries) == 0 {
		return
	}
	// The files of a submodule's own changes are its changes: their counts
	// are the submodule's, those of a submodule within it too.
	children := map[string][]*diff.File{}
	for _, f := range files {
		if f.NestedIn != "" {
			children[f.NestedIn] = append(children[f.NestedIn], f)
		}
	}
	var total func(path string) (adds, dels int)
	total = func(path string) (adds, dels int) {
		for _, f := range children[path] {
			if f.Submodule {
				// Its own counts are those of the changes under it.
				a, d := total(f.Path)
				adds += a
				dels += d
				continue
			}
			adds += f.Additions
			dels += f.Deletions
		}
		return adds, dels
	}
	for _, e := range entries {
		e.Additions, e.Deletions = total(e.Path)
	}
}

// viewedKey is what the files viewed of a source are remembered by: the
// repository's for its work tree and branches, none for commits, which
// do not change.
func viewedKey(root string, src source) string {
	if src.kind == sourceCommit {
		return ""
	}
	return root
}

// isViewed reports whether the user marked the file viewed, as it is now.
func (w *window) isViewed(f *fileState) bool {
	return f.Fingerprint != "" && w.viewed[f.Path] == f.Fingerprint
}

func (w *window) setViewed(f *fileState, viewed bool) {
	fp := ""
	if viewed {
		fp = f.Fingerprint
		w.viewed[f.Path] = fp
	} else {
		delete(w.viewed, f.Path)
	}
	// Only the work tree's and branches' files are remembered: commits
	// do not change.
	if key := viewedKey(w.repo.Root, w.source); key != "" {
		go state.SetViewed(key, f.Path, fp)
	}
	f.collapsed = viewed
	w.publishRows()
	w.publishTree()
}

// maxContent is the size of the files whose contents are loaded.
const maxContent = 2 << 20

// loaded is a file's contents, read and tokenized, or decoded for
// pictures.
type loaded struct {
	file               *fileState // where they go, once known
	oldLines, newLines []string
	oldHL, newHL       [][]highlight.Seg
	oldData, newData   []byte // of pictures
	oldImage, newImage *ui.Bitmap
	path, oldPath      string
}

// read reads both sides of a file: lines of text, or the data of a
// picture. A file of a submodule is read from the submodule's repository.
func (w *window) read(set *contentsSet, f *diff.File, oldRev, newRev string) loaded {
	l := loaded{path: f.Path, oldPath: f.OldPath}
	repo, oldRev, newRev, path, oldPath := w.fileSource(f, oldRev, newRev)
	if repo == nil || f.Submodule {
		return l
	}
	contents, _ := set.get(repo)
	raw := func(rev, path string, limit int) []byte {
		var data []byte
		switch {
		case rev == "":
			data = repo.ReadWorkTree(path)
		case contents != nil:
			data, _ = contents.Read(rev, path)
		}
		if len(data) > limit {
			return nil
		}
		return data
	}
	hasOld := oldRev != "" && f.Status != diff.Added && f.Status != diff.Untracked
	hasNew := f.Status != diff.Deleted
	if f.Binary && isImage(path) {
		if hasOld {
			l.oldData = raw(oldRev, oldPath, maxImage)
		}
		if hasNew {
			l.newData = raw(newRev, path, maxImage)
		}
		return l
	}
	if f.Binary || f.Directory || f.TooLarge {
		return l
	}
	text := func(data []byte) []string {
		if data == nil || diff.IsBinary(data) {
			return nil
		}
		lines := diff.SplitLines(string(data))
		if lines == nil {
			lines = []string{}
		}
		return lines
	}
	if hasOld {
		l.oldLines = text(raw(oldRev, oldPath, maxContent))
	}
	if hasNew {
		l.newLines = text(raw(newRev, path, maxContent))
	}
	return l
}

// contentsSet is the git cat-file of each repository a load reads files
// from: the window's repository, and the ones of the submodules whose own
// changes show.
type contentsSet struct {
	mu    sync.Mutex
	repos map[*git.Repo]*git.Contents
}

// get returns the reader of a repository's files, opening it once, false
// when git refuses it.
func (s *contentsSet) get(repo *git.Repo) (*git.Contents, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.repos == nil {
		s.repos = map[*git.Repo]*git.Contents{}
	}
	if c, ok := s.repos[repo]; ok {
		return c, c != nil
	}
	c, err := repo.NewContents()
	if err != nil {
		c = nil
	}
	s.repos[repo] = c
	return c, c != nil
}

// close stops every git cat-file the set opened.
func (s *contentsSet) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.repos {
		if c != nil {
			c.Close()
		}
	}
}

// fileSource returns where a file's contents are read from: its
// repository, the revisions of each side, and its path within it. A file
// of a submodule's own changes is read from the submodule's repository, at
// the commits git named; when the submodule's work tree changed, its new
// side is the work tree.
func (w *window) fileSource(f *diff.File, oldRev, newRev string) (repo *git.Repo, old, new string, path, oldPath string) {
	if f.NestedIn == "" {
		return w.repo, oldRev, newRev, f.Path, f.OldPath
	}
	root := f.NestedIn + "/"
	path, oldPath = strings.TrimPrefix(f.Path, root), strings.TrimPrefix(f.OldPath, root)
	repo = w.subRepo(f.NestedIn)
	if repo == nil {
		return nil, "", "", path, oldPath
	}
	switch {
	case f.SubDirty:
		if old = f.SubOld; old == "" || zeroHash(old) {
			old = ":0"
		}
		// The submodule's files are its work tree, on the new side.
	case f.SubNew != "":
		old, new = f.SubOld, f.SubNew
	default:
		old = ":0"
	}
	return repo, old, new, path, oldPath
}

// subRepo returns the repository of the submodule at path, nil when it is
// not checked out. The repositories are kept for the window, as the diffs
// keep asking for them.
func (w *window) subRepo(path string) *git.Repo {
	w.subReposMu.Lock()
	defer w.subReposMu.Unlock()
	if w.subRepos == nil {
		w.subRepos = map[string]*git.Repo{}
	}
	if r, ok := w.subRepos[path]; ok {
		return r
	}
	dir := filepath.Join(w.repo.Root, filepath.FromSlash(path))
	repo, err := git.Open(dir)
	if err == nil {
		// A directory git does not know as a repository is part of the
		// one holding it: only the submodule's own root counts.
		if root, err := filepath.EvalSymlinks(repo.Root); err == nil {
			if want, err := filepath.EvalSymlinks(dir); err == nil && root != want {
				repo = nil
			}
		}
	}
	if err != nil {
		repo = nil
	}
	w.subRepos[path] = repo
	return repo
}

// finish colors the lines, and decodes the pictures.
func (l *loaded) finish() {
	l.oldHL = highlight.Lines(l.oldPath, l.oldLines)
	l.newHL = highlight.Lines(l.path, l.newLines)
	if l.oldData != nil {
		l.oldImage, _ = ui.DecodeBitmap(l.oldData)
	}
	if l.newData != nil {
		l.newImage, _ = ui.DecodeBitmap(l.newData)
	}
}

// apply gives the contents to their file, on the main thread.
func (l *loaded) apply() {
	f := l.file
	f.oldLines, f.newLines = l.oldLines, l.newLines
	f.oldHL, f.newHL = l.oldHL, l.newHL
	f.oldImage, f.newImage = l.oldImage, l.newImage
	f.oldSize, f.newSize = len(l.oldData), len(l.newData)
	f.loaded = true
	f.metricsDone = false
	f.spans = nil
}

// maxImage is the size of the pictures shown.
const maxImage = 32 << 20

// isImage reports whether a path is of a picture the app shows.
func isImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".apng", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".ico":
		return true
	}
	return false
}

// loadContents reads both sides of the files, for their colors and their
// unchanged lines, and shows them as they come.
func (w *window) loadContents(gen int, oldRev, newRev string, files []*fileState) {
	defer boostGC()()
	var set contentsSet
	defer set.close()

	jobs := make(chan loaded)
	results := make(chan loaded)
	var wg sync.WaitGroup
	// A few workers: more would take the CPU, and the collector's pauses,
	// from the main thread, which draws the window.
	for range highlightWorkers() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				job.finish()
				results <- job
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, f := range files {
			if w.stale(gen) {
				return
			}
			job := w.read(&set, f.File, oldRev, newRev)
			job.file = f
			jobs <- job
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	var batch []loaded
	flush := func() {
		if len(batch) == 0 {
			return
		}
		done := batch
		batch = nil
		w.update(func() {
			if gen != w.gen {
				return
			}
			for i := range done {
				done[i].apply()
			}
			w.publishRows()
		})
	}
	tick := time.NewTicker(60 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case l, ok := <-results:
			if !ok {
				flush()
				return
			}
			batch = append(batch, l)
		case <-tick.C:
			flush()
		}
	}
}

// boostGC lets the heap grow further between collections while files load:
// Chroma's lexers make much garbage, and every collection has the main
// thread, which allocates as it draws, help with it. The function it
// returns ends the boost.
func boostGC() func() {
	gcBoost.Lock()
	if gcBoost.n == 0 {
		gcBoost.old = debug.SetGCPercent(400)
	}
	gcBoost.n++
	gcBoost.Unlock()
	return func() {
		gcBoost.Lock()
		gcBoost.n--
		if gcBoost.n == 0 {
			debug.SetGCPercent(gcBoost.old)
		}
		gcBoost.Unlock()
	}
}

var gcBoost struct {
	sync.Mutex
	n, old int
}

// highlightWorkers is how many files are highlighted at once.
func highlightWorkers() int { return min(max(runtime.NumCPU()/4, 1), 2) }

func (w *window) stale(gen int) bool { return w.genA.Load() != int64(gen) }

// loadHistory reads the commits of the History tab.
func (w *window) loadHistory() {
	limit := w.historyLimit
	w.historyLoading = true
	w.background(func() {
		commits, err := w.repo.Log(0, limit)
		if err != nil {
			commits = nil
		}
		w.update(func() {
			w.history = commits
			w.historyMore = len(commits) >= limit
			w.historyMoreV.Set(w.historyMore)
			w.historyLoading = false
			w.publishHistory()
		})
	})
}

// How often the work tree is checked for changes, and how long the changes
// must settle before the window reloads them by itself. The settle is a
// debounce: a formatter or a build writing many files, and the delay
// between the checks is a throttle: a busy tree reloads at most that
// often. Variables, so tests need not wait.
var (
	watchFocused = 1500 * time.Millisecond
	watchIdle    = 5 * time.Second
	watchHidden  = 20 * time.Second
	settleQuiet  = 500 * time.Millisecond
	settleMost   = 2 * time.Second
	settleStep   = 200 * time.Millisecond
)

// watch notices changes of the work tree, polling often while the window
// has the focus and rarely while it is in the background.
func (w *window) watch(stop chan struct{}) {
	if w.win == nil {
		return
	}
	for {
		delay := watchIdle
		if w.win.IsFocused() {
			delay = watchFocused
		} else if !w.win.IsVisible() || w.win.IsMinimized() {
			delay = watchHidden
		}
		select {
		case <-stop:
			return
		case <-time.After(delay):
		}
		w.checkChanges(stop)
	}
}

// checkChanges compares the work tree with what the window shows, and
// reloads it by itself once the changes settle: the user need not ask.
func (w *window) checkChanges(stop chan struct{}) {
	var src source
	var sig string
	var busy bool
	w.mainThread(func() { src, sig, busy = w.source, w.signature, w.loading })
	if busy || sig == "" || src.kind == sourceCommit {
		return
	}
	now := w.repo.StatusSignature()
	if now == sig {
		return
	}
	// Debounce: wait for the work tree to stop changing, and reload anyway
	// after settleMost, so that a long build does not starve it.
	last, stable, start := now, time.Now(), time.Now()
	for {
		select {
		case <-stop:
			return
		case <-time.After(settleStep):
		}
		cur := w.repo.StatusSignature()
		if cur != last {
			last, stable = cur, time.Now()
		}
		if time.Since(stable) >= settleQuiet || time.Since(start) >= settleMost {
			break
		}
	}
	w.reload(src)
}

// reload loads the source again, the history, and the files of the work
// tree, when it is still the one shown and nothing is loading.
func (w *window) reload(src source) {
	w.update(func() {
		if w.source != src || w.loading || w.win != nil && w.win.IsDestroyed() {
			return
		}
		w.load()
		w.loadHistory()
		w.loadFiles()
		w.reloadFile()
	})
}

// mainThread runs fn on the main thread, or at once without a window, as
// tests have none.
func (w *window) mainThread(fn func()) {
	if w.win == nil {
		fn()
		return
	}
	mygo.RunOnMain(fn)
}

// refresh loads the source again, the history, and the files of the work
// tree.
func (w *window) refresh() {
	w.load()
	w.loadHistory()
	w.loadFiles()
	w.reloadFile()
}

// place is where the surface stood before a reload: the row at its top,
// by the key the list knows it by, and the line it shows, to fall back on
// when the row is gone.
type place struct {
	key      rowKey
	path     string
	old, new int32
}

// capturePlace remembers where the surface is, before a reload replaces
// the rows around it.
func (w *window) capturePlace() {
	if w.diffListEl == nil {
		return
	}
	first, last := w.diffListEl.Visible()
	if last < first {
		return
	}
	for i := max(first, 0); i <= last && i < len(w.rows); i++ {
		r := &w.rows[i]
		if r.kind == rowCommit || r.kind == rowGroup || int(r.file) >= len(w.files) {
			return
		}
		f := w.files[r.file]
		p := &place{key: w.key(r), path: f.Path}
		if r.kind == rowLine {
			old, new := rowNumbers(r, f)
			p.old, p.new = int32(old), int32(new)
		}
		w.place = p
		return
	}
}

// rowNumbers are the numbers a line row shows on each side, 0 for none.
func rowNumbers(r *row, f *fileState) (int, int) {
	if r.hunk < 0 {
		return int(r.old), int(r.new)
	}
	old, new := 0, 0
	if l := f.lineAt(r.hunk, r.a); l != nil {
		old, new = l.Old, l.New
	}
	if l := f.lineAt(r.hunk, r.b); l != nil {
		if old == 0 {
			old = l.Old
		}
		new = l.New
	}
	return old, new
}

// restorePlace keeps the surface where the last reload found it. The list
// keeps its place by the key of the row it was on, and rows around it
// changing does not move it; only a row that is gone needs the app to
// find the nearest line of the same file, or the file's header.
func (w *window) restorePlace() {
	p := w.place
	if p == nil {
		return
	}
	w.place = nil
	for i := range w.rows {
		if w.key(&w.rows[i]) == p.key {
			// The list keeps the place by the key itself.
			return
		}
	}
	file, header, line, near := -1, -1, -1, -1
	nearest := 0
	for i := range w.rows {
		r := &w.rows[i]
		if r.kind == rowCommit || r.kind == rowGroup || int(r.file) >= len(w.files) {
			continue
		}
		f := w.files[r.file]
		if f.Path != p.path {
			continue
		}
		if file < 0 {
			file = int(r.file)
		}
		if r.kind == rowHeader {
			if header < 0 {
				header = i
			}
			continue
		}
		if r.kind != rowLine {
			continue
		}
		old, new := rowNumbers(r, f)
		if (p.old != 0 && old == int(p.old)) || (p.new != 0 && new == int(p.new)) {
			line = i
		}
		// The nearest line, for when the numbers shifted.
		have, want := new, int(p.new)
		if want == 0 {
			have, want = old, int(p.old)
		}
		if have != 0 && want != 0 {
			if d := max(have-want, want-have); near < 0 || d < nearest {
				near, nearest = i, d
			}
		}
	}
	switch {
	case line >= 0:
		w.scrollDiffTo(line, 0) // s.Start
	case near >= 0:
		w.scrollDiffTo(near, 0)
	case header >= 0:
		w.scrollDiffTo(header, 0)
	default:
		return
	}
	w.setCurrent(file)
}

// openInEditor opens a file of the repository in the user's editor, at a
// line.
func (w *window) openInEditor(path string, line int) {
	abs := filepath.Join(w.repo.Root, filepath.FromSlash(path))
	if _, err := os.Stat(abs); err != nil {
		abs = w.repo.Root
		line = 0
	}
	go func() {
		if err := editor.Open(w.settings.EditorCommand, w.repo.Root, abs, line); err != nil {
			mygo.Dialog.Error(locales.ErrOpenFile(), err.Error())
		}
	}()
}

// fileManagerLabel names the system's file manager in the action that
// shows a path in it: Finder, Explorer or another.
func fileManagerLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return locales.RevealInFinder()
	case "windows":
		return locales.RevealInExplorer()
	}
	return locales.RevealInFileManager()
}

// revealInFileManager shows a path, file or directory, in the system's
// file manager.
func revealInFileManager(path string) {
	mygo.Shell.ShowItemInFolder(path)
}

// abbreviateHome writes the home directory as ~.
func abbreviateHome(p string) string {
	home, err := os.UserHomeDir()
	if err == nil && (p == home || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + p[len(home):]
	}
	return p
}

// errorText is the text of an error for the window.
func errorText(err error) string {
	var ge *git.Error
	if errors.As(err, &ge) && strings.TrimSpace(ge.Stderr) != "" {
		return strings.TrimSpace(ge.Stderr)
	}
	return fmt.Sprint(err)
}

// probeMainThread logs how long the main thread kept a function waiting,
// at worst, over a while: how long the window could not respond.
func probeMainThread(d time.Duration) {
	var worst, total time.Duration
	var slow, n int
	for end := time.Now().Add(d); time.Now().Before(end); n++ {
		start := time.Now()
		mygo.RunOnMain(func() {})
		wait := time.Since(start)
		total += wait
		worst = max(worst, wait)
		if wait > 16*time.Millisecond {
			slow++
		}
		time.Sleep(2 * time.Millisecond)
	}
	log.Printf("main thread: worst wait %v, average %v, %d of %d waits over 16ms", worst, total/time.Duration(max(n, 1)), slow, n)
}

// watchMainThread logs, for GODIFF_DEBUG, whenever the main thread keeps
// a function waiting over 30ms: when the window cannot respond.
func watchMainThread() {
	limit := 30 * time.Millisecond
	if ms, err := strconv.Atoi(os.Getenv("GODIFF_DEBUG_BLOCK_MS")); err == nil {
		limit = time.Duration(ms) * time.Millisecond
	}
	var gc debug.GCStats
	for {
		start := time.Now()
		mygo.RunOnMain(func() {})
		if wait := time.Since(start); wait > limit {
			n := gc.NumGC
			debug.ReadGCStats(&gc)
			pause := time.Duration(0)
			if len(gc.Pause) > 0 {
				pause = gc.Pause[0]
			}
			log.Printf("main thread blocked %v (GC cycles since last: %d, last pause %v)", wait, gc.NumGC-n, pause)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
