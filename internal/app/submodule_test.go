package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/egoist/mygo/ui"
)

// submoduleRepo makes a repository with a committed submodule at sub, and
// returns the repository and its directory: the submodule's own
// repository, which the parent checked out.
func submoduleRepo(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	source := filepath.Join(base, "source")
	writeFile(t, source, "f.txt", "a\nb\nc\n")
	gitIn(t, source, "init", "-q", "-b", "main")
	gitIn(t, source, "config", "user.name", "Ada")
	gitIn(t, source, "config", "user.email", "ada@example.com")
	gitIn(t, source, "add", ".")
	gitIn(t, source, "commit", "-q", "-m", "Init the submodule")

	dir := filepath.Join(base, "parent")
	writeFile(t, dir, "top.txt", "top\n")
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "Ada")
	gitIn(t, dir, "config", "user.email", "ada@example.com")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "Base")
	gitIn(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", source, "sub")
	gitIn(t, dir, "commit", "-q", "-m", "Add the submodule")
	return dir, filepath.Join(dir, "sub")
}

// submoduleFiles returns the submodule's entry and the files of its own
// changes, from the loaded window.
func submoduleFiles(w *window) (entry *fileState, nested []*fileState) {
	for _, f := range w.files {
		if f.Submodule && f.Path == "sub" {
			entry = f
		}
		if f.NestedIn == "sub" {
			nested = append(nested, f)
		}
	}
	return entry, nested
}

func TestSubmoduleCommitChange(t *testing.T) {
	dir, sub := submoduleRepo(t)
	// A commit inside the submodule moves the gitlink the parent records.
	writeFile(t, sub, "f.txt", "a\nB\nc\n")
	gitIn(t, sub, "add", ".")
	gitIn(t, sub, "commit", "-q", "-m", "B")

	w, tt := newTestWindow(t, dir)
	entry, nested := submoduleFiles(w)
	if entry == nil {
		t.Fatalf("no submodule entry: %v", filePaths(w.files))
	}
	if entry.SubOld == "" || entry.SubNew == "" || entry.SubDirty {
		t.Errorf("commits %q..%q dirty %v", entry.SubOld, entry.SubNew, entry.SubDirty)
	}
	if len(nested) != 1 {
		t.Fatalf("nested files %v", filePaths(nested))
	}
	f := nested[0]
	if f.Path != "sub/f.txt" || !f.loaded {
		t.Fatalf("nested %+v", f)
	}
	// The contents come from the submodule's own repository.
	if got := strings.Join(f.oldLines, "|"); got != "a|b|c" {
		t.Errorf("old lines %q", got)
	}
	if got := strings.Join(f.newLines, "|"); got != "a|B|c" {
		t.Errorf("new lines %q", got)
	}
	// The entry shows before the files of its own changes, and counts them.
	ei, fi := slices.Index(w.files, entry), slices.Index(w.files, f)
	if ei < 0 || fi < 0 || ei > fi {
		t.Errorf("places %d, %d", ei, fi)
	}
	if entry.Additions != 1 || entry.Deletions != 1 {
		t.Errorf("counts +%d -%d", entry.Additions, entry.Deletions)
	}
	if note := w.fileNote(entry); !strings.Contains(note, "→") {
		t.Errorf("note %q", note)
	}
	// The tree holds the submodule, with the changes of its own under it.
	if node := w.treeItems["f:sub"]; node == nil || !node.dir || node.file < 0 {
		t.Errorf("submodule node %+v", node)
	}
	// The commit view commits the submodule's gitlink, not its own files.
	w.toggleCommit()
	tt.Frame()
	tt.Frame()
	snapshot(t, tt, "submodule-commit")
	commit := w.commitFiles()
	if len(commit) != 1 || commit[0].Path != "sub" {
		t.Errorf("commit files %v", filePaths(commit))
	}
	if counts := strings.Join(tt.Texts(), " "); !strings.Contains(counts, "sub") {
		t.Errorf("texts %q", counts)
	}
	// Committing stages the submodule's gitlink, not its own files.
	w.subject = "Update the submodule"
	w.subjectV.Set(w.subject)
	w.makeCommit()
	if w.commitDone == "" {
		t.Fatalf("not committed: %s %s", w.commitErr, w.commitOutput)
	}
	if log := gitIn(t, dir, "log", "--format=%s", "-n", "1"); !strings.Contains(log, "Update the submodule") {
		t.Errorf("log %q", log)
	}
	if status := gitIn(t, dir, "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Errorf("the work tree is not clean after committing the submodule: %q", status)
	}
}

// TestSubmoduleRewind covers the note git puts before the colon of a
// submodule's line when its own diff follows: the entry is still made,
// and the changes of its own are read from the submodule's repository.
func TestSubmoduleRewind(t *testing.T) {
	dir, sub := submoduleRepo(t)
	writeFile(t, sub, "f.txt", "a\nB\nc\n")
	gitIn(t, sub, "add", ".")
	gitIn(t, sub, "commit", "-q", "-m", "B")
	gitIn(t, dir, "add", "sub")
	gitIn(t, dir, "commit", "-q", "-m", "Bump the submodule")
	// The submodule goes back before the commit the parent records.
	gitIn(t, sub, "reset", "-q", "--hard", "HEAD~1")

	w, _ := newTestWindow(t, dir)
	entry, nested := submoduleFiles(w)
	if entry == nil {
		t.Fatalf("no submodule entry: %v", filePaths(w.files))
	}
	if entry.SubNote != "rewind" {
		t.Errorf("note %q, want the rewind git named", entry.SubNote)
	}
	if entry.SubOld == "" || entry.SubNew == "" {
		t.Errorf("commits %q..%q", entry.SubOld, entry.SubNew)
	}
	if len(nested) != 1 {
		t.Fatalf("nested files %v", filePaths(nested))
	}
	f := nested[0]
	if f.Path != "sub/f.txt" || f.NestedIn != "sub" {
		t.Errorf("nested %+v", f)
	}
	// Both sides come from the submodule's own commits, not the parent's.
	if got := strings.Join(f.oldLines, "|"); got != "a|B|c" {
		t.Errorf("old lines %q", got)
	}
	if got := strings.Join(f.newLines, "|"); got != "a|b|c" {
		t.Errorf("new lines %q", got)
	}
	if entry.Additions != 1 || entry.Deletions != 1 {
		t.Errorf("counts +%d -%d", entry.Additions, entry.Deletions)
	}
}

// TestSubmoduleUntrackedFiles covers the untracked files inside a
// submodule, which git's diff does not print: they show under the
// submodule's entry, and the entry is made when they are its only changes.
func TestSubmoduleUntrackedFiles(t *testing.T) {
	dir, sub := submoduleRepo(t)
	writeFile(t, sub, "u1.txt", "one\n")
	writeFile(t, sub, "d/u2.txt", "two\n")

	w, tt := newTestWindow(t, dir)
	entry, nested := submoduleFiles(w)
	if entry == nil {
		t.Fatalf("no submodule entry: %v", filePaths(w.files))
	}
	if !entry.SubDirty || entry.SubNote != "" {
		t.Errorf("entry %+v", entry)
	}
	// The entry counts the lines of its own changes.
	if entry.Additions != 2 || entry.Deletions != 0 {
		t.Errorf("counts +%d -%d", entry.Additions, entry.Deletions)
	}
	if len(nested) != 2 {
		t.Fatalf("nested files %v", filePaths(nested))
	}
	for _, f := range nested {
		if f.Status != diff.Untracked || !f.loaded || len(f.newLines) != 1 {
			t.Errorf("nested %+v", f)
		}
	}
	// The entry sorts before the files of its own changes.
	if ei, fi := slices.Index(w.files, entry), slices.Index(w.files, nested[0]); ei > fi {
		t.Errorf("order %v", filePaths(w.files))
	}
	if note := w.fileNote(entry); note == "" {
		t.Error("the submodule has no note")
	}
	// The tree nests the files under the submodule's row.
	node := w.treeItems["f:sub"]
	if node == nil || !node.dir || node.file < 0 {
		t.Fatalf("submodule node %+v", node)
	}
	tt.Frame()
	if !tt.HasText("u1.txt") || !tt.HasText("u2.txt") {
		t.Errorf("the untracked files do not show: %q", tt.Texts())
	}
	// The commit view leaves the files of a submodule's own out: it commits
	// the submodule's gitlink.
	w.toggleCommit()
	tt.Frame()
	tt.Frame()
	for _, f := range w.commitFiles() {
		if f.NestedIn != "" {
			t.Errorf("the commit lists %s, a change of the submodule's own", f.Path)
		}
	}
	snapshot(t, tt, "submodule-untracked")
}

func TestSubmoduleDirtyContent(t *testing.T) {
	dir, sub := submoduleRepo(t)
	writeFile(t, sub, "f.txt", "a\nB\nc\n")
	w, tt := newTestWindow(t, dir)
	entry, nested := submoduleFiles(w)
	if entry == nil || len(nested) != 1 {
		t.Fatalf("entry %+v nested %v", entry, filePaths(nested))
	}
	if !entry.SubDirty {
		t.Errorf("dirty %v: the marker said %q", entry.SubDirty, entry.SubNote)
	}
	f := nested[0]
	if got := strings.Join(f.newLines, "|"); got != "a|B|c" {
		t.Errorf("new lines %q", got)
	}
	// git reads the submodule's work tree, which is where the change is.
	if got := strings.Join(f.oldLines, "|"); got != "a|b|c" {
		t.Errorf("old lines %q", got)
	}
	tt.Frame()
	snapshot(t, tt, "submodule")
	if !tt.HasText("f.txt") {
		t.Errorf("texts %q", tt.Texts())
	}
	// A tag marks the submodule, in its card's header and in the tree.
	if !tt.HasText("Submodule") {
		t.Errorf("no tag on the submodule; texts %q", tt.Texts())
	}
}

func TestSubmoduleRefresh(t *testing.T) {
	dir, sub := submoduleRepo(t)
	w, tt := newTestWindow(t, dir)
	// A change inside the submodule's own work tree, without a commit.
	writeFile(t, sub, "f.txt", "a\nB\nc\n")
	before := w.signature
	// The submodule's dirtiness is part of the work tree's signature.
	if w.repo.StatusSignature() == before {
		t.Error("a change in the submodule did not change the signature")
	}
	writeFile(t, sub, "f.txt", "a\nB\nC\n")
	w.refresh()
	tt.Frame()
	_, nested := submoduleFiles(w)
	if len(nested) != 1 {
		t.Fatalf("nested %v", filePaths(nested))
	}
	if got := strings.Join(nested[0].newLines, "|"); got != "a|B|C" {
		t.Errorf("new lines %q", got)
	}
}

func TestSubmoduleTree(t *testing.T) {
	dir, sub := submoduleRepo(t)
	writeFile(t, sub, "f.txt", "a\nB\nc\n")
	gitIn(t, sub, "add", ".")
	gitIn(t, sub, "commit", "-q", "-m", "B")
	writeFile(t, dir, "top.txt", "top again\n") // so that the tree has two rows
	w, tt := newTestWindow(t, dir)

	// The submodule's row is a directory holding the changes of its own.
	node, ok := w.treeItems["f:sub"]
	if !ok || !node.dir || node.file < 0 {
		t.Fatalf("submodule node %+v", node)
	}
	if len(node.children) != 1 || node.children[0] != "f:sub/f.txt" {
		t.Fatalf("children %v", node.children)
	}
	rows := w.visibleTree()
	for i, r := range rows {
		if r.key != "f:sub" {
			continue
		}
		if i+1 >= len(rows) || rows[i+1].key != "f:sub/f.txt" || rows[i+1].depth != r.depth+1 {
			t.Errorf("the changes of the submodule's own do not nest under it: %v", rows)
		}
	}
	tt.Frame()
	// Choosing its row shows it, and closes the disclosure over the
	// changes of its own, as a click on any directory does.
	box, ok := tt.Find("sub")
	if !ok {
		t.Fatalf("no submodule row; texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: box.X + 4, Y: box.Y + box.H/2})
	tt.Frame()
	if w.treeSel != "f:sub" || !w.closedDirs["f:sub"] {
		t.Errorf("chosen %q, closed %v", w.treeSel, w.closedDirs["f:sub"])
	}
	if w.files[w.current].Path != "sub" {
		t.Errorf("choosing the submodule showed %s", w.files[w.current].Path)
	}
	snapshot(t, tt, "submodule-tree-selected")
	// Another click discloses them again.
	box, ok = tt.Find("sub")
	if !ok {
		t.Fatalf("the submodule's row is gone; texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: box.X + 4, Y: box.Y + box.H/2})
	tt.Frame()
	if w.closedDirs["f:sub"] {
		t.Error("the submodule's row did not open again")
	}
	if !tt.HasText("f.txt") {
		t.Errorf("the changes of the submodule's own did not return; texts %q", tt.Texts())
	}
	// The diff of its own is there, loaded, and can be chosen too.
	nested := -1
	for i, f := range w.files {
		if f.Path == "sub/f.txt" {
			nested = i
		}
	}
	if nested < 0 || !w.files[nested].loaded || len(w.files[nested].Hunks) == 0 {
		t.Fatalf("the submodule's own change did not load: %v", filePaths(w.files))
	}
	box, ok = tt.Find("f.txt")
	if !ok {
		t.Fatalf("no row for the submodule's own change; texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: box.X + 4, Y: box.Y + box.H/2})
	tt.Frame()
	if w.files[w.current].Path != "sub/f.txt" {
		t.Errorf("choosing the submodule's own file showed %s", w.files[w.current].Path)
	}
	snapshot(t, tt, "submodule-tree")
}

func TestSubmoduleOrder(t *testing.T) {
	dir, sub := submoduleRepo(t)
	writeFile(t, sub, "f.txt", "a\nB\nc\n")
	gitIn(t, sub, "add", ".")
	gitIn(t, sub, "commit", "-q", "-m", "B")
	// Files at either side, by name.
	writeFile(t, dir, "aaa.txt", "new\n")
	writeFile(t, dir, "zzz.txt", "new\n")
	w, _ := newTestWindow(t, dir)
	// A submodule's entry sorts as the directory of its own changes: right
	// before them, before the repository's files, as any directory does.
	if got, want := filePaths(w.files), []string{"sub", "sub/f.txt", "aaa.txt", "zzz.txt"}; !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func filePaths(files []*fileState) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}
