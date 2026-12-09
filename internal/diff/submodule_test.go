package diff

import (
	"strings"
	"testing"
)

// submodulePatch is the shape git prints for a changed submodule with
// --submodule=diff: a note of it, then the changes of its own files,
// whose paths are under the submodule's.
const submodulePatch = `Submodule sub 3d62eaa..f420588:
diff --git a/sub/f.txt b/sub/f.txt
index de98044..7be73ce 100644
--- a/sub/f.txt
+++ b/sub/f.txt
@@ -1,3 +1,3 @@
 a
-b
+B
 c
diff --git a/other.txt b/other.txt
index 1111111..2222222 100644
--- a/other.txt
+++ b/other.txt
@@ -1 +1 @@
-old
+new
`

func TestParseSubmoduleNested(t *testing.T) {
	files := Parse([]byte(submodulePatch))
	if len(files) != 3 {
		t.Fatalf("files %d: %+v", len(files), files)
	}
	sub, nested, other := files[0], files[1], files[2]
	if !sub.Submodule || sub.Path != "sub" || sub.Status != Modified {
		t.Errorf("submodule entry %+v", sub)
	}
	if sub.SubOld != "3d62eaa" || sub.SubNew != "f420588" {
		t.Errorf("submodule commits %q..%q", sub.SubOld, sub.SubNew)
	}
	if nested.Path != "sub/f.txt" || nested.NestedIn != "sub" {
		t.Errorf("nested file %+v", nested)
	}
	if nested.SubOld != "3d62eaa" || nested.SubNew != "f420588" {
		t.Errorf("nested commits %q..%q", nested.SubOld, nested.SubNew)
	}
	// The submodule's entry sorts before the files of its own changes.
	if other.Path != "other.txt" || other.NestedIn != "" {
		t.Errorf("other file %+v", other)
	}
	if got := nested.Additions + nested.Deletions; got != 2 {
		t.Errorf("nested counts %d", got)
	}
}

// TestParseSubmoduleRewind covers the note git puts before the colon when
// a diff follows it: the submodule's own changes are still read from its
// entry.
func TestParseSubmoduleRewind(t *testing.T) {
	patch := `Submodule sub 3d62eaa..f420588 (rewind):
diff --git a/sub/f.txt b/sub/f.txt
index de98044..7be73ce 100644
--- a/sub/f.txt
+++ b/sub/f.txt
@@ -1,3 +1,3 @@
 a
-b
+B
 c
`
	files := Parse([]byte(patch))
	if len(files) != 2 {
		t.Fatalf("files %d: %+v", len(files), files)
	}
	sub, nested := files[0], files[1]
	if !sub.Submodule || sub.Path != "sub" || sub.SubNote != "rewind" {
		t.Errorf("submodule entry %+v", sub)
	}
	if sub.SubOld != "3d62eaa" || sub.SubNew != "f420588" {
		t.Errorf("submodule commits %q..%q", sub.SubOld, sub.SubNew)
	}
	if nested.Path != "sub/f.txt" || nested.NestedIn != "sub" {
		t.Errorf("nested file %+v", nested)
	}
}

func TestParseSubmoduleShapes(t *testing.T) {
	for _, tc := range []struct {
		line string
		want submodule
	}{
		{"Submodule sub abc1234..def5678:", submodule{path: "sub", old: "abc1234", new: "def5678"}},
		{"Submodule sp ace abc1234..def5678:", submodule{path: "sp ace", old: "abc1234", new: "def5678"}},
		{"Submodule sub abc1234..def5678 (rewind):", submodule{path: "sub", old: "abc1234", new: "def5678", note: "rewind"}},
		{"Submodule sub 0000000...def5678 (new submodule)", submodule{path: "sub", old: "0000000", new: "def5678", note: "new submodule"}},
		{"Submodule sub abc1234...0000000 (submodule deleted)", submodule{path: "sub", old: "abc1234", new: "0000000", note: "submodule deleted"}},
		{"Submodule sub abc1234..def5678 (commits not present)", submodule{path: "sub", old: "abc1234", new: "def5678", note: "commits not present"}},
		{"Submodule sub contains modified content", submodule{path: "sub", note: "contains modified content", dirty: true}},
		{"Submodule sub contains untracked content", submodule{path: "sub", note: "contains untracked content"}},
		{`Submodule "dir with tab" abc1234..def5678:`, submodule{path: "dir with tab", old: "abc1234", new: "def5678"}},
	} {
		got, ok := parseSubmodule(tc.line)
		if !ok {
			t.Errorf("%q: not a submodule line", tc.line)
			continue
		}
		if got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.line, got, tc.want)
		}
	}
	for _, line := range []string{"diff --git a/x b/x", "Submodule", "Submodule sub", "index abc..def 160000"} {
		if _, ok := parseSubmodule(line); ok {
			t.Errorf("%q: parsed as a submodule", line)
		}
	}
}

func TestParseSubmoduleWithoutChanges(t *testing.T) {
	patch := `Submodule gone abc1234...0000000 (submodule deleted)
diff --git a/x.txt b/x.txt
index 1111111..2222222 100644
--- a/x.txt
+++ b/x.txt
@@ -1 +1 @@
-a
+b
`
	files := Parse([]byte(patch))
	if len(files) != 2 {
		t.Fatalf("files %d: %+v", len(files), files)
	}
	gone := files[0]
	if !gone.Submodule || gone.Path != "gone" || gone.Status != Deleted {
		t.Errorf("deleted submodule %+v", gone)
	}
	if got := gone.SubNote; got != "submodule deleted" {
		t.Errorf("note %q", got)
	}
}

func TestParseSubmoduleMerge(t *testing.T) {
	// git prints both notes of a submodule whose commit and work tree
	// changed.
	patch := `Submodule sub contains modified content
Submodule sub 3e520f1..85a2699:
diff --git a/sub/f.txt b/sub/f.txt
index de98044..7be73ce 100644
--- a/sub/f.txt
+++ b/sub/f.txt
@@ -1,3 +1,3 @@
 a
-b
+B
 c
`
	files := Parse([]byte(patch))
	if len(files) != 2 {
		t.Fatalf("files %d: %+v", len(files), files)
	}
	sub := files[0]
	if !sub.Submodule || !sub.SubDirty || sub.SubOld != "3e520f1" || sub.SubNew != "85a2699" {
		t.Errorf("merged entry %+v", sub)
	}
	if sub.SubNote != "contains modified content" {
		t.Errorf("note %q", sub.SubNote)
	}
}

func TestParseSubmoduleInsideSubmodule(t *testing.T) {
	// git names a submodule of a submodule from the one holding it, while
	// the paths of its changes carry the whole path.
	patch := `Submodule sub contains modified content
Submodule sub 3e520f1..5975060:
diff --git a/sub/f.txt b/sub/f.txt
index de98044..7be73ce 100644
--- a/sub/f.txt
+++ b/sub/f.txt
@@ -1,3 +1,3 @@
 a
-b
+B
 c
Submodule inner 0000000...54558ac (new submodule)
diff --git a/sub/inner/g.txt b/sub/inner/g.txt
new file mode 100644
index 0000000..8548e2e
--- /dev/null
+++ b/sub/inner/g.txt
@@ -0,0 +1,2 @@
+g
+h
`
	files := Parse([]byte(patch))
	var inner, innerFile *File
	for _, f := range files {
		switch f.Path {
		case "sub/inner":
			inner = f
		case "sub/inner/g.txt":
			innerFile = f
		}
	}
	if inner == nil || !inner.Submodule || inner.NestedIn != "sub" {
		t.Fatalf("inner %+v", inner)
	}
	if innerFile == nil || innerFile.NestedIn != "sub/inner" {
		t.Fatalf("inner file %+v", innerFile)
	}
	if inner.SubNew != "54558ac" {
		t.Errorf("inner commit %q", inner.SubNew)
	}
	if !strings.Contains(strings.Join(fileNames(files), " "), "sub/inner/g.txt") {
		t.Errorf("paths %v", fileNames(files))
	}
}

func fileNames(files []*File) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}
