package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestWorkspaceWaitsAndFlushes: the workspace is written once its changes
// settle, and Flush writes the last of them at once.
func TestWorkspaceWaitsAndFlushes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := &Store{path: path}
	s.SetWorkspace([][]string{{"one"}, {"two"}}, []int{0, 1}, 1)
	if _, err := os.Stat(path); err == nil {
		t.Fatal("the workspace was written before its changes settled")
	}
	s.SetWorkspace([][]string{{"one", "two"}, {"three"}}, []int{1, 0}, 0)
	s.Flush()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got storeData
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"one", "two"}, {"three"}}; !slices.EqualFunc(got.Tabs, want, slices.Equal) {
		t.Errorf("tabs %q, want %q", got.Tabs, want)
	}
	if want := []int{1, 0}; !slices.Equal(got.TabCurrent, want) {
		t.Errorf("current tabs %v, want %v", got.TabCurrent, want)
	}
	if got.ActiveWindow != 0 {
		t.Errorf("active window %d, want 0", got.ActiveWindow)
	}
}
