package app

import "testing"

func TestUIFontSize(t *testing.T) {
	cfg.Update(func(s *Settings) { s.UIFontSize, s.UIFontFamily = 0, "" })
	t.Cleanup(func() { cfg.Update(func(s *Settings) { s.UIFontSize, s.UIFontFamily = 0, "" }) })
	w, tt := newTestWindow(t, testRepo(t))
	tt.Frame()
	before, ok := tt.Find("Total:")
	if !ok {
		t.Fatalf("texts %q", tt.Texts())
	}

	// The interface's text grows, as the code's keeps its own size.
	cfg.Update(func(s *Settings) { s.UIFontSize = 17 })
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find("Total:")
	if !ok {
		t.Fatalf("texts %q", tt.Texts())
	}
	if after.H <= before.H {
		t.Errorf("the interface's text did not grow: %v -> %v", before.H, after.H)
	}
	if got := w.lineHeight(); got != 21 {
		t.Errorf("the code's line height changed: %v", got)
	}
	if got := uiSize(13); got <= 13 {
		t.Errorf("uiSize(13) = %v", got)
	}

	// The system's own size again.
	cfg.Update(func(s *Settings) { s.UIFontSize = 0 })
	tt.Frame()
	tt.Frame()
	back, _ := tt.Find("Total:")
	if back.H != before.H {
		t.Errorf("the interface's text did not return: %v -> %v", before.H, back.H)
	}
}

func TestUIFontFamily(t *testing.T) {
	cfg.Update(func(s *Settings) { s.UIFontSize, s.UIFontFamily = 0, "" })
	t.Cleanup(func() { cfg.Update(func(s *Settings) { s.UIFontSize, s.UIFontFamily = 0, "" }) })
	_, tt := newTestWindow(t, testRepo(t))
	tt.Frame()

	families := uiFamilies()
	if len(families) == 0 {
		t.Skip("the system lists no font families")
	}
	family := families[0]
	for _, f := range families {
		if f == "Courier New" {
			family = f
		}
	}
	cfg.Update(func(s *Settings) { s.UIFontFamily = family })
	tt.Frame()
	if uiThemed.Font != family {
		t.Errorf("the frame's theme draws %q, want %q", uiThemed.Font, family)
	}
}
