package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUIFontSize(t *testing.T) {
	cfg.Update(func(s *Settings) { s.UIFontSize, s.UIFontFamily = 0, "" })
	t.Cleanup(func() { cfg.Update(func(s *Settings) { s.UIFontSize, s.UIFontFamily = 0, "" }) })
	w, tt := newTestWindow(t, testRepo(t))
	// The window follows the system's appearance, which the tester
	// records, so that the theme goes back to it when the settings say
	// so.
	tt.SetDark(false)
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
	if got := typeScale(17); got <= 1 {
		t.Errorf("typeScale(17) = %v", got)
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
	if t2 := themeFor(ui.LightTheme(), cfg.Get(), ui.Preferences{TextScale: 1}); t2 == nil || t2.Font != family {
		t.Errorf("the window's theme draws %+v, want %q", t2, family)
	}
}
