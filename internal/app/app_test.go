package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/easyx-dev/godiff/internal/config"
	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMain(m *testing.M) {
	// Keep the user's settings out of the tests, and the tests' out of them.
	dir, _ := os.MkdirTemp("", "godiff-config")
	cfg = config.Open(filepath.Join(dir, "godiff.jsonc"))
	settingsV.Set(cfg.Get())
	cfg.OnChange(func(s Settings) { settingsV.Set(s) })
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com", "GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, dir, path, content string) {
	t.Helper()
	full := filepath.Join(dir, path)
	os.MkdirAll(filepath.Dir(full), 0o755)
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const mainGo = `package main

import "fmt"

func greet(name string) string {
	return "Hello, " + name
}

func main() {
	fmt.Println(greet("world"))
}
`

// testRepo makes a repository with a commit and changes on top of it.
func testRepo(t *testing.T) string {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "Ada")
	gitIn(t, dir, "config", "user.email", "ada@example.com")
	var long strings.Builder
	for i := range 60 {
		long.WriteString("line ")
		long.WriteString(strings.Repeat("x", i%7))
		long.WriteString("\n")
	}
	writeFile(t, dir, "main.go", mainGo)
	writeFile(t, dir, "docs/long.txt", long.String())
	writeFile(t, dir, "old.txt", "bye\n")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "First commit")

	writeFile(t, dir, "main.go", strings.Replace(mainGo, `"Hello, " + name`, `"Hi, " + name + "!"`, 1))
	writeFile(t, dir, "docs/long.txt", strings.Replace(long.String(), "line xxxxx\n", "line changed\n", 1))
	writeFile(t, dir, "src/new.go", "package src\n\n// New is new.\nfunc New() {}\n")
	os.Remove(filepath.Join(dir, "old.txt"))
	return dir
}

// newTestWindow opens a window's state on a repository, loaded.
func newTestWindow(t *testing.T, dir string) (*window, *ui.Tester) {
	t.Helper()
	repo, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := newWindow(repo, source{})
	w.settings = cfg.Get()
	w.sidebarShown, w.sidebarWidth = true, sidebarDefault
	w.sidebarShownV.Set(true)
	w.sidebarWidthV.Set(sidebarDefault)
	w.load()
	w.loadHistory()
	tt := ui.NewTester(w.view, 1280, 860)
	tt.Frame()
	return w, tt
}

// snapshot saves the tester's frame in $GODIFF_SNAPSHOTS, to look at.
func snapshot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("GODIFF_SNAPSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

func TestReview(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	if len(w.files) != 4 {
		t.Fatalf("files: %d", len(w.files))
	}
	for _, f := range w.files {
		if !f.loaded {
			t.Errorf("%s not loaded", f.Path)
		}
	}
	for _, want := range []string{"main.go", "new.go", "old.txt", "long.txt", "Total:"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	snapshot(t, tt, "review")

	// The gap of unchanged lines shows them.
	if !tt.HasText("51 unmodified lines") {
		t.Fatalf("no gap in %q", tt.Texts())
	}
	if err := tt.Click("51 unmodified lines"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("51 unmodified lines") {
		t.Error("the gap did not expand")
	}

	// Viewed collapses a file.
	f := w.files[0]
	if err := tt.Click("Viewed"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.isViewed(f) || !f.collapsed {
		t.Errorf("%s: viewed %v, collapsed %v", f.Path, w.isViewed(f), f.collapsed)
	}
}

func TestUnified(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	if err := tt.Click("Unified"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.split() {
		t.Error("still split")
	}
	snapshot(t, tt, "unified")
}

func TestReviewListReturnsAfterEmptyView(t *testing.T) {
	for _, name := range []string{"filter", "load error", "commit"} {
		t.Run(name, func(t *testing.T) {
			w, tt := newTestWindow(t, testRepo(t))
			switch name {
			case "filter":
				w.filter = "no-such-file"
				w.filterV.Set("no-such-file")
				w.buildTree()
				w.publishTree()
				w.publishRows()
			case "load error":
				w.loadErr = errors.New("unable to load changes")
				w.loadErrV.Set(w.loadErr)
			case "commit":
				w.toggleCommitOpen(true)
			}
			// A request to focus the review waits until its list returns.
			w.focusList = true
			tt.Frame()
			tt.Frame()
			if _, ok := tt.Find("Changes"); ok || !w.focusList {
				t.Fatal("the hidden review was built or took focus")
			}
			if _, ok := tt.Find("Changed files"); name == "filter" && ok {
				t.Fatal("the empty file tree was built")
			}
			tt.Key(0, ui.KeyJ)
			if w.selHunk >= 0 {
				t.Fatal("review shortcuts ran while its list was hidden")
			}

			w.filter, w.loadErr, w.commitOpen = "", nil, false
			w.filterV.Set("")
			w.loadErrV.Set(nil)
			w.commitOpenV.Set(false)
			w.buildTree()
			w.publishTree()
			w.publishRows()
			tt.Frame()
			if !tt.Focused("Changes") || w.focusList {
				t.Fatal("the returning review did not take focus")
			}
			tt.Key(0, ui.KeyJ)
			if w.selHunk < 0 {
				t.Fatal("review shortcuts did not return")
			}
		})
	}
}

func TestFind(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	w.finding = true
	w.findingV.Set(true)
	tt.Frame()
	tt.Type("hi")
	tt.Frame()
	if len(w.matches) != 1 {
		t.Fatalf("matches %+v for %q", w.matches, w.query)
	}
	snapshot(t, tt, "find")
	if w.files[w.matches[0].file].Path != "main.go" {
		t.Errorf("match in %s", w.files[w.matches[0].file].Path)
	}
	// Only the files with a match show.
	if tt.HasText("new.go") {
		t.Error("new.go shows while finding")
	}
}

func TestCommit(t *testing.T) {
	dir := testRepo(t)
	w, tt := newTestWindow(t, dir)
	if err := tt.Click("Commit"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.commitOpen {
		t.Fatal("commit view closed")
	}
	tt.Type("Greet louder")
	tt.Frame()
	snapshot(t, tt, "commit")
	// Leave new.go out.
	if err := tt.Click("src/new.go"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if w.commitDone == "" {
		t.Fatalf("not committed: %s %s", w.commitErr, w.commitOutput)
	}
	log := gitIn(t, dir, "log", "--format=%s", "-n", "1", "--name-status")
	if !strings.Contains(log, "Greet louder") || strings.Contains(log, "new.go") || !strings.Contains(log, "D\told.txt") {
		t.Errorf("log:\n%s", log)
	}
	if !strings.Contains(gitIn(t, dir, "status", "--porcelain"), "?? src/") {
		t.Error("new.go was committed")
	}
}

func TestHistory(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	if err := tt.Click("History (⌘2)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Uncommitted changes") || !tt.HasText("First commit") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("First commit"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if w.source.kind != sourceCommit || len(w.files) != 3 {
		t.Fatalf("source %+v, %d files", w.source, len(w.files))
	}
	snapshot(t, tt, "history")
}

func TestHistoryTakesFocus(t *testing.T) {
	// A clean work tree: the review has no rows to take the focus as the
	// window opens, so the history shows and takes it.
	dir := testRepo(t)
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "Second commit")
	w, tt := newTestWindow(t, dir)
	if w.tab != 1 || !tt.Focused("History") {
		t.Fatalf("tab %d: the history did not take the focus", w.tab)
	}
	// Down goes to the commit under the uncommitted changes.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if w.source.kind != sourceCommit || w.commit == nil || w.commit.Subject != "Second commit" {
		t.Fatalf("after Down: source %+v", w.source)
	}
	if err := tt.Click("First commit"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if w.source.kind != sourceCommit || len(w.rows) == 0 {
		t.Fatalf("source %+v, %d rows", w.source, len(w.rows))
	}
	// The commit's rows came, but the history keeps the focus it took.
	if !tt.Focused("History") {
		t.Error("the history lost the focus")
	}
}

func TestPalette(t *testing.T) {
	cfg.Update(func(s *Settings) { s.DiffStyle = "split" })
	w, tt := newTestWindow(t, testRepo(t))
	w.paletteOpenAt(true)
	tt.Frame()
	tt.Type("toggle diff layout")
	tt.Frame()
	snapshot(t, tt, "palette")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if w.paletteOpen || cfg.Get().DiffStyle != "unified" {
		t.Errorf("open %v, style %s", w.paletteOpen, cfg.Get().DiffStyle)
	}
	cfg.Update(func(s *Settings) { s.DiffStyle = "split" })
}

func TestTree(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	// Clicking a file in the tree scrolls the review to it.
	box, ok := tt.Find("old.txt")
	if !ok {
		t.Fatal("no old.txt")
	}
	tt.ClickAt(ui.Point{X: box.X + 4, Y: box.Y + box.H/2})
	tt.Frame()
	if w.files[w.current].Path != "old.txt" || w.treeSel != "f:old.txt" {
		t.Fatalf("current %s, chosen %q", w.files[w.current].Path, w.treeSel)
	}
	if !tt.Focused("Changed files") {
		t.Error("the tree did not take the focus")
	}
	// Up goes to the file above.
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if w.files[w.current].Path != "main.go" {
		t.Errorf("after Up: %s", w.files[w.current].Path)
	}
	snapshot(t, tt, "tree")
	// Left on a directory closes it.
	w.treeSel = "d:docs"
	w.treeSelV.Set("d:docs")
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if !w.closedDirs["d:docs"] || len(w.visibleTree()) != 5 {
		t.Errorf("docs not closed: %v", w.visibleTree())
	}
}

func TestDark(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	tt.SetDark(true)
	w.nextHunk(1)
	tt.Frame()
	snapshot(t, tt, "dark")
}

func TestHorizontalScroll(t *testing.T) {
	dir := testRepo(t)
	writeFile(t, dir, "main.go", strings.Replace(mainGo, `"Hello, " + name`, `"Hello, " + name + "`+strings.Repeat("long ", 80)+`"`, 1))
	w, tt := newTestWindow(t, dir)
	box, ok := tt.Find("package main")
	if !ok {
		t.Fatal("no main.go")
	}
	// The surface scrolls the file under the pointer sideways.
	tt.MoveTo(ui.Point{X: box.X + 40, Y: box.Y + box.H/2})
	tt.Frame()
	tt.Scroll(ui.Point{X: box.X + 40, Y: box.Y + box.H/2}, 120, 0)
	tt.Frame()
	if w.hscrollAt("main.go").Peek() <= 0 {
		t.Errorf("hscroll %v", w.hscroll)
	}
	tt.Scroll(ui.Point{X: box.X + 40, Y: box.Y + box.H/2}, 0, 40)
	tt.Frame()
	if w.hscrollAt("main.go").Peek() <= 0 {
		t.Errorf("vertical scroll changed hscroll %v", w.hscroll)
	}
	snapshot(t, tt, "hscroll")
}

func pngOf(t *testing.T, w, h int, c color.Color) string {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x/8+y/8)%2 == 0 {
				img.Set(x, y, c)
			}
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.String()
}

func TestImage(t *testing.T) {
	dir := testRepo(t)
	writeFile(t, dir, "logo.png", pngOf(t, 64, 48, color.NRGBA{200, 40, 40, 255}))
	gitIn(t, dir, "add", "logo.png")
	gitIn(t, dir, "commit", "-q", "-m", "Add a logo")
	writeFile(t, dir, "logo.png", pngOf(t, 96, 48, color.NRGBA{40, 90, 220, 255}))
	w, tt := newTestWindow(t, dir)
	var logo *fileState
	for _, f := range w.files {
		if f.Path == "logo.png" {
			logo = f
		}
	}
	if logo == nil || logo.oldImage == nil || logo.newImage == nil {
		t.Fatalf("logo %+v", logo)
	}
	w.revealFile(slices.Index(w.files, logo))
	tt.Frame()
	if !tt.HasText("New · 96×48 · " + formatBytes(logo.newSize)) {
		t.Errorf("texts %q", tt.Texts())
	}
	snapshot(t, tt, "image")
}

func TestParseArgs(t *testing.T) {
	dir := testRepo(t)
	gitIn(t, dir, "branch", "feature")
	for _, tc := range []struct {
		args []string
		want source
		dir  string
		file string
	}{
		{nil, source{}, dir, ""},
		{[]string{"HEAD"}, source{kind: sourceCommit, ref: "HEAD"}, dir, ""},
		{[]string{"feature"}, source{kind: sourceBranch, ref: "feature"}, dir, ""},
		{[]string{"--commit", "main"}, source{kind: sourceCommit, ref: "main"}, dir, ""},
		{[]string{"docs"}, source{}, filepath.Join(dir, "docs"), ""},
		{[]string{"HEAD~0", "./docs"}, source{kind: sourceCommit, ref: "HEAD~0"}, filepath.Join(dir, "docs"), ""},
		{[]string{"main.go"}, source{}, dir, filepath.Join(dir, "main.go")},
		{[]string{"./main.go"}, source{}, dir, filepath.Join(dir, "main.go")},
		{[]string{"docs/long.txt"}, source{}, filepath.Join(dir, "docs"), filepath.Join(dir, "docs", "long.txt")},
	} {
		req, err := parseArgs(tc.args, dir)
		if err != nil {
			t.Errorf("%v: %v", tc.args, err)
			continue
		}
		if req.src != tc.want || req.dir != tc.dir || req.file != tc.file {
			t.Errorf("%v: got %+v, file %q; want %+v in %s, file %q", tc.args, req.src, req.file, tc.want, tc.dir, tc.file)
		}
	}
	if _, err := parseArgs([]string{"nonexistent-ref"}, dir); err == nil {
		t.Error("no error for an unknown ref")
	}
}

func TestBranchCompare(t *testing.T) {
	dir := testRepo(t)
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "Second")
	writeFile(t, dir, "local.txt", "uncommitted\n")
	repo, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	first := strings.TrimSpace(gitIn(t, dir, "rev-list", "--max-parents=0", "HEAD"))
	gitIn(t, dir, "branch", "base", first)
	w := newWindow(repo, source{kind: sourceBranch, ref: "base"})
	w.settings = config.DefaultSettings()
	w.load()
	paths := map[string]bool{}
	for _, f := range w.files {
		paths[f.Path] = true
	}
	// The commit on top of base and the uncommitted file.
	for _, p := range []string{"main.go", "src/new.go", "old.txt", "local.txt"} {
		if !paths[p] {
			t.Errorf("no %s in %v", p, paths)
		}
	}
	tt := ui.NewTester(w.view, 1280, 860)
	tt.Frame()
	if !tt.HasText("Local + branch vs base") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestSettingsPage(t *testing.T) {
	cfg.Update(func(s *Settings) { s.Theme = "dark"; s.CodeLineHeight = 0 })
	defer cfg.Update(func(s *Settings) { s.Theme = "system" })
	w, tt := newTestWindow(t, testRepo(t))
	w.openSettings()
	tt.Frame()
	if !w.settingsOpen {
		t.Fatal("the settings did not open")
	}
	snapshot(t, tt, "settings")
	box, ok := tt.Find("Light")
	if !ok {
		t.Fatal("no Light segment")
	}
	tt.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	tt.Frame()
	if cfg.Get().Theme != "light" {
		t.Errorf("theme %s", cfg.Get().Theme)
	}
	// A field's label names its switch, and a click on it turns it over.
	label, ok := tt.Find("Word wrap")
	if !ok {
		t.Fatal("no Word wrap field")
	}
	tt.ClickAt(ui.Point{X: label.X + label.W/2, Y: label.Y + label.H/2})
	tt.Frame()
	tt.Frame()
	if !cfg.Get().WordWrap {
		t.Error("the word wrap switch did not toggle")
	}
	cfg.Update(func(s *Settings) { s.WordWrap = false })
}

func TestLineHeight(t *testing.T) {
	w, _ := newTestWindow(t, testRepo(t))
	if got := w.lineHeight(); got != 21 {
		t.Errorf("derived line height %v, want 21", got)
	}
	w.settings.CodeLineHeight = 30
	if got := w.lineHeight(); got != 30 {
		t.Errorf("line height %v, want 30", got)
	}
}

func TestHoverCursor(t *testing.T) {
	_, tt := newTestWindow(t, testRepo(t))
	box, ok := tt.Find("main.go")
	if !ok {
		t.Fatal("no main.go")
	}
	tt.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	tt.Frame()
	if got := tt.Cursor(); got != style.CursorPointer {
		t.Errorf("cursor %v, want pointer", got)
	}
}

func TestSelectCode(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	idx := -1
	for i, f := range w.files {
		if f.Path == "main.go" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("no main.go")
	}
	w.revealFile(idx)
	tt.Frame()
	box, ok := tt.Find("package main")
	if !ok {
		t.Fatalf("no code line; texts %q", tt.Texts())
	}
	// The pointer over code is an I-beam.
	tt.MoveTo(ui.Point{X: box.X + 6, Y: box.Y + box.H/2})
	tt.Frame()
	if got := tt.Cursor(); got != style.CursorText {
		t.Errorf("cursor over code %v, want text", got)
	}
	// Dragging the pointer down the lines, then Cmd+C copies them.
	tt.Press(ui.Point{X: box.X + 6, Y: box.Y + box.H/2}, 0)
	tt.MoveTo(ui.Point{X: box.X + 6, Y: box.Y + 60})
	tt.Release(ui.Point{X: box.X + 6, Y: box.Y + 60})
	tt.Frame()
	snapshot(t, tt, "select-code")
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, "package main") {
		t.Errorf("clipboard %q", got)
	}
}

func TestAppIcon(t *testing.T) {
	icon := appIconPNG()
	if icon == nil {
		t.Fatal("the icon could not be read from the resources")
	}
	img, err := ui.DecodeBitmap(icon)
	if err != nil {
		t.Fatalf("the icon is not a PNG: %v", err)
	}
	if w, h := img.Size(); w != 1024 || h != 1024 {
		t.Errorf("icon %dx%d, want 1024×1024", w, h)
	}
	// The macOS catalog is committed, so a build without Xcode ships it.
	if st, err := os.Stat(filepath.Join("..", "..", "icon", "Assets.car")); err == nil && st.Size() == 0 {
		t.Error("icon/Assets.car is empty")
	}
}

func TestAbout(t *testing.T) {
	a := &about{}
	if png := appIconPNG(); png != nil {
		b, err := ui.DecodeBitmap(png)
		if err != nil {
			t.Fatal(err)
		}
		a.bitmap = b
	}
	tt := ui.NewTester(a.view, 360, 330)
	tt.Frame()
	snapshot(t, tt, "about")
	if !tt.HasText("Godiff") || !tt.HasText("Version") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestChinese(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(nil) })
	_, tt := newTestWindow(t, testRepo(t))
	tt.Frame()
	snapshot(t, tt, "chinese")
	if !tt.HasText("变更的文件") || !tt.HasText("合计") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestUntrackedRowText(t *testing.T) {
	w := &window{}
	f := &fileState{File: &diff.File{Untracked: 3, Directory: true}}
	if got := f.Name(); got != "3 untracked files not shown" {
		t.Errorf("name %q", got)
	}
	if got := w.fileNote(f); got != "3 untracked files are not shown." {
		t.Errorf("note %q", got)
	}
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	if got := f.Name(); got != "未显示 3 个未跟踪文件" {
		t.Errorf("name zh %q", got)
	}
	if got := w.fileNote(f); got != "3 个未跟踪文件未显示。" {
		t.Errorf("note zh %q", got)
	}
	dir := &fileState{File: &diff.File{Path: "vendor", UntrackedDir: true, Directory: true}}
	if got := w.fileNote(dir); got != "未跟踪的目录默认折叠。" {
		t.Errorf("dir note zh %q", got)
	}
}

func TestFileIcons(t *testing.T) {
	dir := testRepo(t)
	for _, p := range []string{"web/App.tsx", "web/api.ts", "web/site.css", "package.json", "Dockerfile", ".gitignore", "README.md", "ci.yml", "lib.rs", "tool.py"} {
		writeFile(t, dir, p, "x\n")
	}
	w, tt := newTestWindow(t, dir)
	tt.SetDark(true)
	tt.Frame()
	snapshot(t, tt, "file-icons")
	want := map[string]string{"web/App.tsx": "react", "web/api.ts": "typescript", "Dockerfile": "docker", ".gitignore": "git", "main.go": "go", "docs/long.txt": "text"}
	for _, f := range w.files {
		if token, ok := want[f.Path]; ok && (f.kind == nil || f.kind.Token != token) {
			t.Errorf("%s: icon %+v, want %s", f.Path, f.kind, token)
		}
	}
}

// TestDiffLineCopiesPathWithLine: a line's menu copies its path with the
// line's number, in place of the path alone.
func TestDiffLineCopiesPathWithLine(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	idx := -1
	for i, f := range w.files {
		if f.Path == "main.go" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("no main.go")
	}
	w.revealFile(idx)
	tt.Frame()
	box, ok := tt.Find("package main")
	if !ok {
		t.Fatalf("no code line; texts %q", tt.Texts())
	}
	// The code's text has a menu of its own, so the row's opens clear of it.
	tt.RightClickAt(ui.Point{X: box.X + box.W + 8, Y: box.Y + box.H/2})
	menu := tt.Menu()
	if !slices.Contains(menu, locales.CopyPathWithLine()) || !slices.Contains(menu, fileManagerLabel()) {
		t.Fatalf("menu %q, want the path with its line and the file manager", menu)
	}
	if slices.Contains(menu, locales.CopyPath()) {
		t.Errorf("menu %q copies the path alone too", menu)
	}
	if err := tt.ChooseMenuItem(locales.CopyPathWithLine()); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Clipboard(), "main.go:1"; got != want {
		t.Errorf("clipboard %q, want %q", got, want)
	}
}

// TestPaletteReopensAfterEscape: closing the command bar with Escape
// leaves the shortcut to open it with one press again.
func TestPaletteReopensAfterEscape(t *testing.T) {
	w, tt := newTestWindow(t, testRepo(t))
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if !w.paletteOpenV.Peek() {
		t.Fatal("the shortcut did not open the command bar")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.paletteOpenV.Peek() {
		t.Fatal("Escape did not close the command bar")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if !w.paletteOpenV.Peek() || !w.paletteOpen {
		t.Fatalf("the shortcut did not open the command bar again: signal %v, model %v", w.paletteOpenV.Peek(), w.paletteOpen)
	}
}
