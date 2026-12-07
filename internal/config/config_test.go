package config

import (
	"fmt"
	"slices"
	"testing"
)

func TestSettingsNormalize(t *testing.T) {
	s := Settings{CodeLineHeight: 100, Language: "fr"}
	s.normalize()
	if s.CodeLineHeight != 48 || s.Language != "zh" {
		t.Errorf("got line height %v, language %q", s.CodeLineHeight, s.Language)
	}
	s = Settings{CodeLineHeight: 1, Language: "en"}
	s.normalize()
	if s.CodeLineHeight != 12 || s.Language != "en" {
		t.Errorf("got line height %v, language %q", s.CodeLineHeight, s.Language)
	}
	// Zero keeps the line height derived from the font size.
	s = Settings{}
	s.normalize()
	if s.CodeLineHeight != 0 || s.Language != "zh" {
		t.Errorf("got line height %v, language %q", s.CodeLineHeight, s.Language)
	}
}

func TestRecent(t *testing.T) {
	s := &Store{}
	for i := range maxRecent + 2 {
		s.AddRecent(fmt.Sprintf("/repo%d", i))
	}
	got := s.Recent()
	if len(got) != maxRecent || got[0] != fmt.Sprintf("/repo%d", maxRecent+1) {
		t.Fatalf("got %v", got)
	}
	// Opening one again brings it first, once.
	if !s.AddRecent("/repo5") {
		t.Error("moving a repository first changed nothing")
	}
	if s.AddRecent("/repo5") {
		t.Error("the first repository changed the list")
	}
	got = s.Recent()
	if got[0] != "/repo5" || len(got) != maxRecent || slices.Index(got[1:], "/repo5") >= 0 {
		t.Errorf("got %v", got)
	}
	s.ClearRecent()
	if len(s.Recent()) != 0 {
		t.Error("the list was not cleared")
	}
}
