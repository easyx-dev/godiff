package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/internal/highlight"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	md "github.com/egoist/mygo/ui/markdown"
)

// browseState is the Files tab: the work tree's directories, the tree that
// shows them, and the file the viewer shows.
type browseState struct {
	// The work tree's directories, read as they open: a directory's
	// entries, and which of them are directories, and which git ignores.
	dirs    map[string][]browseEntry
	isDir   map[string]bool
	ignored map[string]bool
	// openDir are the directories whose children show.
	open map[string]bool
	// reading are the directories being read in the background, and
	// dirGen counts loads, to drop the reads of an earlier one.
	reading map[string]bool
	dirGen  int
	// paths are the files git knows, which the filter searches; filterView
	// and filterDir are the tree the filter shows instead, of the first
	// matches only, which shown counts.
	paths      []string
	filterView map[string][]browseEntry
	filterDir  map[string]bool
	matches    int // how many files the filter matches
	shown      int // how many of them the tree shows
	filter     string
	sel        string // the row chosen, a path
	row        int    // its row, -1 for none
	// pending is the path to choose once the tree holds its directories,
	// as the tree is read.
	pending string
	loaded  bool
	loading bool
	err     error
	gen     int // counts loads, to drop the results of older ones

	// The file shown: its path, the absolute path it reads from, its
	// content, and what the viewer made of it.
	filePath  string
	abs       string
	source    bool // the user chose the source rather than the preview
	data      []byte
	binary    bool
	tooBig    bool
	missing   bool
	fileErr   error
	busy      bool
	fileGen   int
	image     *ui.Bitmap
	video     *ui.VideoPlayer
	imageW    int
	imageH    int
	editor    *uieditor.State
	editorKey string
	markdown  md.Options
	mdTheme   *md.Theme
	mdKey     string
	wv        *mygo.WebView
	wvPath    string

	// The signals the views follow.
	rowsV        *ui.Signal[[]treeRow]
	selV         *ui.Signal[string]
	filterV      *ui.Signal[string]
	filterFocusV *ui.Signal[bool]
	stateV       *ui.Signal[browseStateKind]
	loadedV      *ui.Signal[bool]
	errV         *ui.Signal[error]
	filePathV    *ui.Signal[string]
	bodyV        *ui.Signal[fileBodyKey]
	sizeV        *ui.Signal[[2]int]
	countsV      *ui.Signal[[2]int]
	// list and scroll are the tree's list element and where it is scrolled
	// to: the handlers act on them.
	list   *ui.ListElement[treeRow, string]
	scroll *ui.ScrollState
}

// browseStateKind is what the Files tab's sidebar shows.
type browseStateKind uint8

const (
	browseLoading browseStateKind = iota // the tree is being read
	browseEmpty                          // nothing to show
	browseTree                           // the tree
)

// fileBodyKey is what the viewer shows, as a value two states compare by:
// the viewer's body is made anew as it changes.
type fileBodyKey struct {
	busy     bool
	missing  bool
	fileErr  bool
	binary   bool
	kind     fileView
	source   bool
	hasData  bool
	hasImage bool
	note     string // why it shows no picture
	wv       bool
}

// init makes the signals of a browse state.
func (b *browseState) init() {
	b.rowsV = ui.NewSignalFunc([]treeRow(nil), nil)
	b.selV = ui.NewSignal("")
	b.filterV = ui.NewSignal("")
	b.filterFocusV = ui.NewSignal(false)
	b.stateV = ui.NewSignal(browseLoading)
	b.loadedV = ui.NewSignal(false)
	b.errV = ui.NewSignal[error](nil)
	b.filePathV = ui.NewSignal("")
	b.bodyV = ui.NewSignal(fileBodyKey{})
	b.sizeV = ui.NewSignal([2]int{})
	b.countsV = ui.NewSignal([2]int{})
	b.scroll = ui.NewScrollState()
	if b.open == nil {
		b.open = map[string]bool{}
	}
	if b.dirs == nil {
		b.dirs = map[string][]browseEntry{}
	}
	if b.isDir == nil {
		b.isDir = map[string]bool{}
	}
	if b.ignored == nil {
		b.ignored = map[string]bool{}
	}
}

// publishBrowse gives the rows of the Files tree to the view, and the
// state the sidebar shows.
func (w *window) publishBrowse() {
	b := &w.browse
	b.rowsV.Set(w.browseRows())
	switch {
	case !b.loaded:
		b.stateV.Set(browseLoading)
	case len(w.treeEntries("")) == 0:
		b.stateV.Set(browseEmpty)
	default:
		b.stateV.Set(browseTree)
	}
}

// publishFileBody gives the viewer's state to the view.
func (w *window) publishFileBody() {
	b := &w.browse
	k := fileBodyKey{busy: b.busy, missing: b.missing, fileErr: b.fileErr != nil, binary: b.binary, kind: viewKindOf(b.filePath), source: b.source, hasData: b.data != nil, hasImage: b.image != nil}
	if k.kind == viewImage && b.image == nil {
		k.note = locales.NoteNoPreview()
	}
	if k.kind == viewWeb {
		k.wv = b.wv != nil
	}
	b.sizeV.Set([2]int{b.imageW, b.imageH})
	b.bodyV.Set(k)
}

// browseEntry is an entry of a directory of the work tree: its name, the
// path it shows under, whether it is a directory, and whether git's ignore
// rules match it, which shows it dimmed.
type browseEntry struct {
	name    string
	path    string
	dir     bool
	ignored bool
}

// fileView is how a file shows in the viewer.
type fileView uint8

const (
	viewText     fileView = iota // its text
	viewMarkdown                 // rendered Markdown
	viewWeb                      // HTML or SVG, in the system web view
	viewImage                    // a picture
)

// viewKindOf returns how a file shows, by its extension.
func viewKindOf(path string) fileView {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown", ".mkd", ".mdx":
		return viewMarkdown
	case ".html", ".htm", ".svg":
		return viewWeb
	}
	if isImage(path) {
		return viewImage
	}
	return viewText
}

// previewable reports whether a kind has a preview, rather than its source
// alone.
func (k fileView) previewable() bool { return k != viewText }

// maxImageSide is the longest side of a picture the viewer decodes to:
// larger pictures are scaled down as they load, which keeps memory bounded.
const maxImageSide = 2048

// loadPicture makes the picture of a file: an animated GIF or PNG plays as
// a video, any other picture decodes to a bitmap scaled to maxImageSide,
// and both report the size they show.
func loadPicture(data []byte, path string) (*ui.Bitmap, *ui.VideoPlayer, int, int) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".gif" {
		if d, err := ui.NewGIFDecoder(data); err == nil {
			if p, err := ui.NewVideoPlayer(d); err == nil {
				p.SetLoop(true)
				w, h := p.Size()
				return nil, p, w, h
			}
		}
	}
	if ext == ".apng" || (ext == ".png" && bytes.Contains(data, []byte("acTL"))) {
		if d, err := ui.NewAPNGDecoder(data); err == nil {
			if p, err := ui.NewVideoPlayer(d); err == nil {
				p.SetLoop(true)
				w, h := p.Size()
				return nil, p, w, h
			}
		}
	}
	bmp, err := ui.DecodeBitmapScaled(data, maxImageSide)
	if err != nil {
		return nil, nil, 0, 0
	}
	w, h := ui.ImageSize(bmp)
	return bmp, nil, int(w), int(h)
}

// filtering reports whether the tree shows the filter's files rather than
// the work tree's directories.
func (b *browseState) filtering() bool { return strings.TrimSpace(b.filter) != "" }

// dirEntries reads a directory of the work tree, in the order a file tree
// shows its entries: its directories, then its files, each by name. The
// .git directory never shows, and a symbolic link to a directory opens as
// one. It touches no UI, so a load reads directories off the UI thread.
func dirEntries(repo *git.Repo, dir string) ([]browseEntry, error) {
	full := repo.Root
	if dir != "" {
		abs, err := repo.AbsPath(dir)
		if err != nil {
			return nil, err
		}
		full = abs
	}
	list, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	entries := make([]browseEntry, 0, len(list))
	for _, d := range list {
		name := d.Name()
		if name == ".git" {
			continue
		}
		child := name
		if dir != "" {
			child = dir + "/" + name
		}
		isDir := d.IsDir()
		if !isDir && d.Type()&fs.ModeSymlink != 0 {
			if fi, err := os.Stat(filepath.Join(full, name)); err == nil && fi.IsDir() {
				isDir = true
			}
		}
		entries = append(entries, browseEntry{name: name, path: child, dir: isDir})
	}
	slices.SortStableFunc(entries, compareEntries)
	if len(entries) == 0 {
		// Nothing to mark, and nothing to ask git: the directory's own flag
		// was set by the directory holding it.
		return entries, nil
	}
	// Which of them git's ignore rules match, to show them dimmed: a
	// directory they match holds nothing but ignored paths.
	check := make([]string, 0, len(entries)+1)
	if dir != "" {
		check = append(check, dir)
	}
	for _, e := range entries {
		check = append(check, e.path)
	}
	ignored := repo.Ignored(check)
	if dir != "" && ignored[dir] {
		for i := range entries {
			entries[i].ignored = true
		}
		return entries, nil
	}
	for i := range entries {
		entries[i].ignored = ignored[entries[i].path]
	}
	return entries, nil
}

// compareEntries orders two entries as a file tree shows them: directories
// before files, each by name.
func compareEntries(a, b browseEntry) int {
	if a.dir != b.dir {
		if a.dir {
			return -1
		}
		return 1
	}
	return git.ComparePaths(a.name, b.name)
}

// treeEntries returns the entries of a directory, as the tree shows them:
// the filter's when it is on, the work tree's otherwise, read in the
// background as it opens. A directory being read shows nothing until it
// comes, which is a frame or two.
func (w *window) treeEntries(dir string) []browseEntry {
	b := &w.browse
	if b.filtering() {
		return b.filterView[dir]
	}
	if e, ok := b.dirs[dir]; ok {
		return e
	}
	w.readDir(dir)
	return b.dirs[dir]
}

// readDir reads a directory of the work tree in the background, once, and
// keeps its entries: reading it, and asking git which of them it ignores,
// takes a git process and a directory listing of the UI thread.
func (w *window) readDir(dir string) {
	b := &w.browse
	if b.reading[dir] {
		return
	}
	if b.reading == nil {
		b.reading = map[string]bool{}
	}
	b.reading[dir] = true
	gen := b.dirGen
	repo := w.repo
	w.background(func() {
		e, err := dirEntries(repo, dir)
		w.update(func() {
			delete(b.reading, dir)
			if gen != b.dirGen {
				return
			}
			if err != nil && dir == "" {
				b.err = err
				b.errV.Set(err)
			}
			w.setEntries(dir, e)
			if b.pending != "" {
				// The tree read the directory holding the file to choose.
				w.selectPath(b.pending)
			}
			if dir == "" {
				b.loaded = true
				b.loadedV.Set(true)
			}
			w.publishBrowse()
		})
	})
}

// setEntries keeps a directory's entries, and what each of them is: a
// directory, and one git ignores.
func (w *window) setEntries(dir string, e []browseEntry) {
	b := &w.browse
	b.dirs[dir] = e
	for _, x := range e {
		b.isDir[x.path] = x.dir
		b.ignored[x.path] = x.ignored
	}
}

// treeDir reports whether a key of the Files tree is a directory.
func (w *window) treeDir(key string) bool {
	b := &w.browse
	if b.filtering() {
		return b.filterDir[key]
	}
	return b.isDir[key]
}

// treeBranch reports whether a directory shows an arrow, and whether
// anything is under it: what was read has said, a directory that was not
// read yet is read as it opens.
func (w *window) treeBranch(key string) bool {
	b := &w.browse
	if b.filtering() {
		return len(b.filterView[key]) > 0
	}
	if e, ok := b.dirs[key]; ok {
		return len(e) > 0
	}
	return b.isDir[key]
}

// treeOpen reports whether a directory shows its children: all of them
// while the filter is on, the ones the user opened otherwise.
func (w *window) treeOpen(key string) bool {
	if w.browse.filtering() {
		return true
	}
	return w.browse.open[key]
}

// treeToggle opens or closes a directory, and does nothing while the
// filter shows its own tree.
func (w *window) treeToggle(key string) {
	if w.browse.filtering() {
		return
	}
	w.browse.open[key] = !w.browse.open[key]
	w.publishBrowse()
}

// splitPath splits a path into the directory holding it and its name.
func splitPath(path string) (dir, name string) {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[:i], path[i+1:]
	}
	return "", path
}

// browseRows lists the rows of the Files tree, inside the directories
// open, as the rows draw them.
func (w *window) browseRows() []treeRow {
	b := &w.browse
	var rows []treeRow
	sel := b.selV.Peek()
	focused := b.list != nil && b.list.FocusWithin()
	var walk func(entries []browseEntry, depth int)
	walk = func(entries []browseEntry, depth int) {
		for _, e := range entries {
			open := w.treeOpen(e.path)
			r := treeRow{key: e.path, depth: depth, name: e.name, path: filepath.Base(e.path), label: e.path, muted: e.ignored}
			if e.dir {
				r.kind = treeRowDir
				r.branch = w.treeBranch(e.path)
				r.open = open
				r.icon = iconFolder
			} else {
				r.kind = treeRowFile
				icon, color := pathIcon(e.path)
				r.icon, r.iconColor = icon, color
				if ch := w.byPath[e.path]; ch != nil {
					selNow := sel == e.path
					fr := w.treeFileRow(ch, e.name, e.path, selNow, focused, e.ignored)
					fr.key, fr.depth = e.path, depth
					r = fr
				}
			}
			rows = append(rows, r)
			if e.dir && open {
				walk(w.treeEntries(e.path), depth+1)
			}
		}
	}
	walk(w.treeEntries(""), 0)
	return rows
}

// loadFiles lists the files git knows, for the filter, and reads the work
// tree's directories again for the tree: files added or removed outside
// the app show, as they do in the review.
func (w *window) loadFiles() {
	b := &w.browse
	if b.loading {
		return
	}
	b.loading = true
	b.gen++
	b.dirGen++ // reads in flight are read again
	gen := b.gen
	// The directories the tree had read are read again, off the UI thread.
	read := make([]string, 0, len(b.dirs)+1)
	for dir := range b.dirs {
		read = append(read, dir)
	}
	read = append(read, "")
	repo := w.repo
	w.background(func() {
		paths, err := repo.Files()
		dirs := map[string][]browseEntry{}
		isDir := map[string]bool{}
		ignored := map[string]bool{}
		var rootErr error
		for _, dir := range read {
			e, err := dirEntries(repo, dir)
			if err != nil {
				if dir == "" {
					rootErr = err
				}
				continue
			}
			dirs[dir] = e
			for _, x := range e {
				isDir[x.path] = x.dir
				ignored[x.path] = x.ignored
			}
		}
		w.update(func() {
			if b.gen != gen {
				return
			}
			b.loading, b.loaded = false, true
			b.loadedV.Set(true)
			b.paths = paths
			b.dirs, b.isDir, b.ignored = dirs, isDir, ignored
			b.err = err
			if rootErr != nil {
				b.err = rootErr
			}
			b.errV.Set(b.err)
			// The row chosen is found again by its path, or left to none,
			// and the filter's own tree is built again: a row chosen while
			// the directories were read, as the file a command opened,
			// keeps its place.
			sel, pending := b.sel, b.pending
			b.sel, b.row = "", -1
			if !b.filtering() {
				w.selectPath(sel)
				if pending != "" {
					w.selectPath(pending)
				}
			}
			w.filterFiles()
			w.publishBrowse()
		})
	})
}

// filterFiles builds the tree the filter shows: the first of the files git
// knows that match, and the directories holding them, all open so that a
// match deep in the tree shows.
func (w *window) filterFiles() {
	b := &w.browse
	if !b.filtering() {
		b.filterView, b.filterDir = nil, nil
		b.matches, b.shown = 0, 0
		return
	}
	paths, total := matchFiles(b.paths, strings.TrimSpace(b.filter), filesFilterMax)
	b.filterView, b.filterDir = pathIndex(paths)
	b.matches, b.shown = total, len(paths)
	b.countsV.Set([2]int{b.matches, b.shown})
	b.sel, b.row = "", -1
}

// filesFilterMax is how many of the files a filter matches the tree holds:
// a query of a letter or two matches most of a repository, and a tree of
// all of it is no finder.
const filesFilterMax = 2000

// matchFiles returns the paths that match the query, and how many do: the
// first max of them, and all of them.
func matchFiles(paths []string, q string, max int) (matched []string, total int) {
	for _, p := range paths {
		if !fuzzyMatch(p, q) {
			continue
		}
		total++
		if len(matched) < max {
			matched = append(matched, p)
		}
	}
	return matched, total
}

// pathIndex groups paths by the directory holding them, a directory's
// children in the order a file tree shows them.
func pathIndex(paths []string) (map[string][]browseEntry, map[string]bool) {
	view := map[string][]browseEntry{}
	dirs := map[string]bool{}
	seen := map[string]bool{}
	for _, p := range paths {
		parts := strings.Split(p, "/")
		parent := ""
		for i, name := range parts {
			child := name
			if parent != "" {
				child = parent + "/" + name
			}
			if !seen[child] {
				seen[child] = true
				dir := i < len(parts)-1
				view[parent] = append(view[parent], browseEntry{name: name, path: child, dir: dir})
				if dir {
					dirs[child] = true
				}
			}
			if i < len(parts)-1 {
				parent = child
			}
		}
	}
	for parent, list := range view {
		slices.SortStableFunc(list, compareEntries)
		view[parent] = list
	}
	return view, dirs
}

// selectPath chooses a path's row again, when the tree shows it. A path
// the tree does not hold yet waits for the directories holding it to be
// read: a read that finishes chooses it again. Nothing waits for a path
// that its directory, read already, does not hold.
func (w *window) selectPath(path string) {
	if path == "" {
		return
	}
	b := &w.browse
	dir, name := splitPath(path)
	found := false
	for _, e := range w.treeEntries(dir) {
		if e.name == name {
			found = true
			break
		}
	}
	if !found {
		if b.sel == path {
			b.sel, b.row = "", -1
		}
		if _, read := b.dirs[dir]; read && b.pending == path {
			b.pending = ""
		}
		return
	}
	for i, r := range w.browseRows() {
		if r.key == path {
			b.sel, b.row = path, i
			b.selV.Set(path)
			if b.list != nil {
				b.list.ScrollTo(i, s.Start)
			}
			if b.pending == path {
				b.pending = ""
			}
			return
		}
	}
	// The directories holding it are still being read: pending waits, and
	// the read that finishes chooses the row.
}

// showFile shows a file of the work tree in the Files tab, its tree open
// on the directories holding it and its row chosen.
func (w *window) showFile(path string) {
	b := &w.browse
	w.setTab(2)
	w.sidebarShown = true
	w.sidebarShownV.Set(true)
	if b.filtering() {
		b.filter = ""
		b.filterV.Set("")
		w.filterFiles()
	}
	dir, _ := splitPath(path)
	for dir != "" {
		b.open[dir] = true
		dir, _ = splitPath(dir)
	}
	b.pending = path
	w.openFile(path)
	if b.filePath == path {
		w.selectPath(path)
	}
	w.publishBrowse()
}

// filesSidebar is the Files tab in the sidebar: the tree of the work tree,
// drawn as the changed files' tree is.
func (w *window) filesSidebar() {
	b := &w.browse
	if !b.loaded {
		if !b.loading {
			w.loadFiles()
		}
	}
	ui.DynamicOn(b.stateV.Get, func(st browseStateKind) {
		switch st {
		case browseLoading:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
				ui.Text(locales.LoadingDots()).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
			})
		case browseEmpty:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
				ui.Text(func() string {
					switch {
					case b.errV.Get() != nil:
						return errorText(b.errV.Get())
					case b.filtering():
						return locales.NoMatchingFiles()
					}
					return locales.EmptyRepository()
				}).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
		default:
			w.filesTree(ui.Current())
		}
	})
}

// filesTree draws the tree of the work tree.
func (w *window) filesTree(c *ui.Context) {
	b := &w.browse
	w.tree(&treeView{
		Rows:   b.rowsV,
		Sel:    b.selV,
		Scroll: b.scroll,
		List:   &b.list,
		Label:  locales.AllFiles(),
		Toggle: w.treeToggle,
		Choose: func(key string) {
			b.sel = key
			if b.selV.Peek() != key {
				b.selV.Set(key)
			}
			if !w.treeDir(key) {
				w.openFile(key)
			}
		},
		Menu: func(m *ui.Menu, key string) { w.treePathMenu(c, m, key) },
	})
	ui.Watch(b.selV.Get, func(key, prev string) {
		if key == prev || key == b.sel {
			return
		}
		b.sel = key
		if key != "" && !w.treeDir(key) {
			w.openFile(key)
		}
	})
}

// openFile reads a file of the work tree and shows it in the viewer. The
// file shown already keeps its place; one that is missing, too large or
// unreadable is read again, as it may have come back.
func (w *window) openFile(path string) {
	b := &w.browse
	if path == "" || (path == b.filePath && b.fileErr == nil && !b.missing && !b.tooBig) {
		return
	}
	b.filePath = path
	b.filePathV.Set(path)
	b.abs, _ = w.repo.AbsPath(path)
	if b.video != nil {
		b.video.Close()
		b.video = nil
	}
	b.data, b.image, b.editor, b.editorKey = nil, nil, nil, ""
	b.imageW, b.imageH = 0, 0
	b.wvPath, b.markdown = "", md.Options{}
	b.binary, b.tooBig, b.missing, b.fileErr = false, false, false, nil
	b.busy = true
	b.fileGen++
	gen := b.fileGen
	kind := viewKindOf(path)
	limit := int64(maxContent)
	if kind == viewImage {
		limit = maxImage
	}
	w.publishFileBody()
	w.background(func() {
		data, tooLarge, err := w.repo.ReadFile(path, limit)
		w.update(func() {
			if b.fileGen != gen || b.filePath != path {
				return
			}
			b.busy = false
			switch {
			case err != nil:
				b.missing = errors.Is(err, fs.ErrNotExist)
				b.fileErr = err
			case tooLarge:
				b.tooBig = true
			case kind == viewImage:
				b.image, b.video, b.imageW, b.imageH = loadPicture(data, path)
			case diff.IsBinary(data):
				b.binary, b.data = true, data
			default:
				b.data = data
				if kind == viewMarkdown {
					b.markdown = md.Options{LoadImage: md.FileImages(filepath.Dir(b.abs))}
				}
			}
			if kind == viewWeb {
				w.ensureWebView()
			}
			w.publishFileBody()
		})
	})
	w.publishFileBody()
}

// reloadFile reads the file the viewer shows again, as the work tree
// changed. A file that did not change keeps what the viewer made of it,
// the editor's place included: the work tree changes around it all the
// time.
func (w *window) reloadFile() {
	b := &w.browse
	path := b.filePath
	if path == "" {
		return
	}
	kind := viewKindOf(path)
	limit := int64(maxContent)
	if kind == viewImage {
		limit = maxImage
	}
	b.fileGen++
	gen := b.fileGen
	w.background(func() {
		data, tooLarge, err := w.repo.ReadFile(path, limit)
		w.update(func() {
			if b.fileGen != gen || b.filePath != path {
				return
			}
			if err == nil && !tooLarge && !b.missing && b.fileErr == nil && kind != viewImage &&
				bytes.Equal(data, b.data) {
				return
			}
			b.missing = errors.Is(err, fs.ErrNotExist)
			b.fileErr = err
			b.tooBig = tooLarge
			b.busy = false
			if b.video != nil {
				b.video.Close()
				b.video = nil
			}
			b.image = nil
			switch {
			case err != nil || tooLarge:
				b.data = nil
			case kind == viewImage:
				b.image, b.video, b.imageW, b.imageH = loadPicture(data, path)
			case diff.IsBinary(data):
				b.binary, b.data = true, data
			default:
				b.binary, b.data = false, data
				if kind == viewMarkdown {
					b.markdown = md.Options{LoadImage: md.FileImages(filepath.Dir(b.abs))}
				}
				if b.editor != nil {
					b.editor.Buffer.Reset(string(data))
				}
			}
			if kind == viewWeb {
				b.wvPath = ""
			}
			w.publishFileBody()
		})
	})
}

// changedFile returns the change of a path, nil when it did not change.
func (w *window) changedFile(path string) *fileState { return w.byPath[path] }

// fileEditorState is the read-only editor showing the file's source, kept
// across frames and set again as the settings or the appearance change.
func (w *window) fileEditorState(c *ui.Context) *uieditor.State {
	b := &w.browse
	if b.editor == nil {
		buf := uieditor.NewBuffer(string(b.data))
		buf.SetLanguage(uieditor.LanguageFor(b.filePath))
		b.editor = &uieditor.State{Buffer: buf, ReadOnly: true, LineNumbers: uieditor.LineNumbersOn}
		b.editorKey = ""
	}
	// The view rebuilds on its own key as the theme changes (viewerKey):
	// the options are set from the theme as it is now.
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	if key := w.editorKey(t); b.editorKey != key {
		w.applyEditorOptions(b.editor, t)
		b.editorKey = key
	}
	return b.editor
}

// editorKey identifies the font, the settings and the appearance the
// editor's options were set from.
func (w *window) editorKey(t *ui.Theme) string {
	return fmt.Sprint(w.codeFont(), w.codeSize(), w.lineHeight(), w.settings.WordWrap, w.settings.ShowWhitespace, t.Dark, t.Accent)
}

// applyEditorOptions gives the editor the code font, the settings and the
// theme the app's own colors make.
func (w *window) applyEditorOptions(st *uieditor.State, t *ui.Theme) {
	st.Font = uieditor.Font{Family: w.codeFont(), Size: w.codeSize()}
	if size := w.codeSize(); size > 0 {
		st.LineHeight = w.lineHeight() / size
	} else {
		st.LineHeight = 0
	}
	st.SoftWrap = w.settings.WordWrap
	if w.settings.ShowWhitespace {
		st.Whitespace = uieditor.WhitespaceAll
	} else {
		st.Whitespace = uieditor.WhitespaceSelection
	}
	st.Theme = editorTheme(t)
	st.Refresh()
}

// editorTheme colors the code editor with the app's own syntax colors, so
// that a file's source reads as the diffs do.
func editorTheme(t *ui.Theme) *uieditor.Theme {
	th := uieditor.DefaultTheme(t)
	th.Background = pal.codeBg
	th.Text = pal.code
	th.LineNumber = pal.lineNumber
	set := func(k uieditor.TokenKind, class highlight.Class) {
		th.Tokens[k] = uieditor.TokenStyle{Color: pal.syntax[class]}
	}
	set(uieditor.TokenKeyword, highlight.Keyword)
	set(uieditor.TokenType, highlight.Type)
	set(uieditor.TokenFunction, highlight.Function)
	set(uieditor.TokenVariable, highlight.Plain)
	set(uieditor.TokenProperty, highlight.Property)
	set(uieditor.TokenConstant, highlight.LangConst)
	set(uieditor.TokenNumber, highlight.Number)
	set(uieditor.TokenString, highlight.String)
	set(uieditor.TokenEscape, highlight.Escape)
	set(uieditor.TokenRegexp, highlight.Regexp)
	set(uieditor.TokenComment, highlight.Comment)
	set(uieditor.TokenOperator, highlight.Keyword)
	set(uieditor.TokenPunctuation, highlight.Plain)
	set(uieditor.TokenTag, highlight.Tag)
	set(uieditor.TokenAttribute, highlight.Attribute)
	set(uieditor.TokenMeta, highlight.Preproc)
	set(uieditor.TokenHeading, highlight.Heading)
	set(uieditor.TokenInserted, highlight.Inserted)
	set(uieditor.TokenDeleted, highlight.Deleted)
	return th
}

// markdownCodeColors colors the code blocks of a document with the app's
// own syntax colors.
func markdownCodeColors() *md.CodeColors {
	cc := md.DefaultCodeColors()
	cc.Text = pal.code
	set := func(k uieditor.TokenKind, class highlight.Class) {
		cc.Tokens[k] = md.TokenStyle{Color: pal.syntax[class]}
	}
	set(uieditor.TokenKeyword, highlight.Keyword)
	set(uieditor.TokenType, highlight.Type)
	set(uieditor.TokenFunction, highlight.Function)
	set(uieditor.TokenVariable, highlight.Plain)
	set(uieditor.TokenProperty, highlight.Property)
	set(uieditor.TokenConstant, highlight.LangConst)
	set(uieditor.TokenNumber, highlight.Number)
	set(uieditor.TokenString, highlight.String)
	set(uieditor.TokenEscape, highlight.Escape)
	set(uieditor.TokenRegexp, highlight.Regexp)
	set(uieditor.TokenComment, highlight.Comment)
	set(uieditor.TokenOperator, highlight.Keyword)
	set(uieditor.TokenPunctuation, highlight.Plain)
	set(uieditor.TokenTag, highlight.Tag)
	set(uieditor.TokenAttribute, highlight.Attribute)
	set(uieditor.TokenMeta, highlight.Preproc)
	set(uieditor.TokenHeading, highlight.Heading)
	set(uieditor.TokenInserted, highlight.Inserted)
	set(uieditor.TokenDeleted, highlight.Deleted)
	return cc
}

// fileFind opens the editor's find bar over the file, as ⌘F does in a code
// editor.
func (w *window) fileFind() {
	if b := &w.browse; b.editor != nil {
		b.editor.Run(uieditor.Find)
	}
}
