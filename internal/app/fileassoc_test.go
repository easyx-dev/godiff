package app

import (
	"errors"
	"testing"

	"github.com/easyx-dev/godiff/internal/config"
	"github.com/easyx-dev/godiff/internal/fileassoc"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// fileassocStub replaces the system's default application behind the
// window, for a test, and puts the real ones back when it ends.
func fileassocStub(t *testing.T, own string, handlers map[string]string) {
	t.Helper()
	oldOwn, oldSet, oldApp := ownBundleID, setDefaultHandler, currentDefaultApp
	oldState := state
	state = &config.Store{}
	t.Cleanup(func() {
		ownBundleID, setDefaultHandler, currentDefaultApp = oldOwn, oldSet, oldApp
		state = oldState
	})
	ownBundleID = func() string { return own }
	setDefaultHandler = func(ty fileassoc.Type, id string) error {
		handlers[ty.Ext[0]] = id
		return nil
	}
	currentDefaultApp = func(ty fileassoc.Type) (fileassocCurrent, error) {
		id := handlers[ty.Ext[0]]
		return fileassocCurrent{name: appNameOf(id), id: id}, nil
	}
}

// appNameOf names an application of a bundle identifier for the test.
func appNameOf(id string) string {
	switch id {
	case "dev.easyx-dev.godiff":
		return "Godiff"
	case "com.apple.TextEdit":
		return "TextEdit"
	}
	return ""
}

// lastFileassocRow returns the index of the row of an extension.
func lastFileassocRow(t *testing.T, a *fileassocWindow, ext string) int {
	t.Helper()
	for i, r := range a.rows {
		if r.typ.Ext[0] == ext {
			return i
		}
	}
	t.Fatalf("no row for .%s", ext)
	return -1
}

// TestFileAssociationsWindow: the window shows the types with the current
// default application, takes Godiff's place and hands the type back to the
// application it replaced.
func TestFileAssociationsWindow(t *testing.T) {
	handlers := map[string]string{"md": "com.apple.TextEdit"}
	fileassocStub(t, "dev.easyx-dev.godiff", handlers)
	a := newFileassocWindow()
	a.refresh()
	md := lastFileassocRow(t, a, "md")
	if a.rows[md].ours || a.rows[md].appName != "TextEdit" {
		t.Fatalf("md row %+v", a.rows[md])
	}
	tt := ui.NewTester(a.view, 560, 620)
	tt.Frame()
	if !tt.HasText(locales.FileAssocCurrent("TextEdit")) {
		t.Errorf("no current app: %q", tt.Texts())
	}
	// Checking it makes Godiff the default application, and remembers the
	// one it replaced.
	a.toggle(md)
	tt.Frame()
	if !a.rows[md].ours || handlers["md"] != "dev.easyx-dev.godiff" {
		t.Fatalf("md row %+v, handler %q", a.rows[md], handlers["md"])
	}
	if got := state.FileHandler("md"); got.ID != "com.apple.TextEdit" || got.Name != "TextEdit" {
		t.Errorf("remembered %+v", got)
	}
	if !tt.HasText(locales.FileAssocCurrent(mygo.App.Name())) {
		t.Errorf("no Godiff as current: %q", tt.Texts())
	}
	// Unchecking hands it back.
	a.toggle(md)
	tt.Frame()
	if a.rows[md].ours || handlers["md"] != "com.apple.TextEdit" {
		t.Fatalf("md row %+v, handler %q", a.rows[md], handlers["md"])
	}
	if got := state.FileHandler("md"); got.ID != "" {
		t.Errorf("still remembered %+v", got)
	}
}

// TestFileAssociationsNoPrevious: a type Godiff took without remembering
// its application says so, and keeps Godiff as its default.
func TestFileAssociationsNoPrevious(t *testing.T) {
	handlers := map[string]string{"md": "dev.easyx-dev.godiff"}
	fileassocStub(t, "dev.easyx-dev.godiff", handlers)
	a := newFileassocWindow()
	a.refresh()
	md := lastFileassocRow(t, a, "md")
	a.toggle(md)
	if a.rows[md].err == nil || !a.rows[md].ours || handlers["md"] != "dev.easyx-dev.godiff" {
		t.Fatalf("row %+v, handler %q", a.rows[md], handlers["md"])
	}
	tt := ui.NewTester(a.view, 560, 620)
	tt.Frame()
	if !tt.HasText(a.rows[md].err.Error()) {
		t.Errorf("the error does not show: %q", tt.Texts())
	}
}

// TestFileAssociationsError keeps the row as it was when setting the
// default fails.
func TestFileAssociationsError(t *testing.T) {
	handlers := map[string]string{}
	fileassocStub(t, "dev.easyx-dev.godiff", handlers)
	setDefaultHandler = func(ty fileassoc.Type, id string) error { return errors.New("nope") }
	a := newFileassocWindow()
	a.refresh()
	md := lastFileassocRow(t, a, "md")
	a.toggle(md)
	if a.rows[md].err == nil || a.rows[md].ours {
		t.Fatalf("row %+v", a.rows[md])
	}
	if got := state.FileHandler(a.rows[md].typ.Ext[0]); got.ID != "" {
		t.Errorf("remembered %+v", got)
	}
}

// TestFileAssociationsRowsWait: a row is not changed before the
// application the system opens its type with is read, as the application
// to hand the type back to would be lost.
func TestFileAssociationsRowsWait(t *testing.T) {
	handlers := map[string]string{"md": "com.apple.TextEdit"}
	fileassocStub(t, "dev.easyx-dev.godiff", handlers)
	a := newFileassocWindow()
	md := lastFileassocRow(t, a, "md")
	a.toggle(md)
	if handlers["md"] != "com.apple.TextEdit" || a.rows[md].ours {
		t.Fatalf("row %+v changed before it was read, handler %q", a.rows[md], handlers["md"])
	}
	a.refresh()
	a.toggle(md)
	if handlers["md"] != "dev.easyx-dev.godiff" {
		t.Fatalf("handler %q", handlers["md"])
	}
	if got := state.FileHandler("md"); got.ID != "com.apple.TextEdit" || got.Name != "TextEdit" {
		t.Errorf("remembered %+v", got)
	}
}

// TestFileAssociationsOutsideBundle: outside a bundle the window says why
// it does nothing.
func TestFileAssociationsOutsideBundle(t *testing.T) {
	fileassocStub(t, "", map[string]string{})
	a := newFileassocWindow()
	a.refresh()
	tt := ui.NewTester(a.view, 560, 620)
	tt.Frame()
	if !tt.HasText(locales.FileAssocUnavailable()) {
		t.Errorf("no note about the bundle: %q", tt.Texts())
	}
}
