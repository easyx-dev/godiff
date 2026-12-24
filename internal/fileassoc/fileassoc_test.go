package fileassoc

import (
	"strings"
	"testing"
)

// TestTypes: the list names every kind of file, with lower case extensions
// without dots, each once.
func TestTypes(t *testing.T) {
	types := Types()
	if len(types) == 0 {
		t.Fatal("no types")
	}
	seen := map[string]bool{}
	for _, ty := range types {
		if ty.Name == "" {
			t.Errorf("%v has no name", ty.Ext)
		}
		if len(ty.Ext) == 0 {
			t.Errorf("%q has no extension", ty.Name)
		}
		for _, ext := range ty.Ext {
			if ext == "" || ext != strings.ToLower(ext) || strings.HasPrefix(ext, ".") {
				t.Errorf("%q: extension %q is not lower case without a dot", ty.Name, ext)
			}
			if seen[ext] {
				t.Errorf("extension %q is listed twice", ext)
			}
			seen[ext] = true
		}
	}
	for _, ext := range []string{"md", "txt", "js", "ts", "json"} {
		if !seen[ext] {
			t.Errorf("no type for %q", ext)
		}
	}
}
