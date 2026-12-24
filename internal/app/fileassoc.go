package app

import (
	"fmt"
	"strings"
	"sync"

	"github.com/easyx-dev/godiff/internal/config"
	"github.com/easyx-dev/godiff/internal/fileassoc"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The system's default application, behind functions the tests replace.
var (
	// ownBundleID returns the bundle identifier of the running app.
	ownBundleID = fileassoc.OwnBundleID
	// setDefaultHandler makes the app of a bundle identifier the one the
	// system opens files of a type with.
	setDefaultHandler = fileassoc.SetDefaultHandler
	// currentDefaultApp names the app the system opens files of a type with.
	currentDefaultApp = func(t fileassoc.Type) (app fileassocCurrent, err error) {
		a, err := mygo.Shell.DefaultApp("file:///godiff." + t.Ext[0])
		return fileassocCurrent{name: a.Name, id: a.ID}, err
	}
)

// fileassocCurrent is the application the system opens files of a type with.
type fileassocCurrent struct {
	name string
	id   string
}

// fileassocRow is one type in the default file types window.
type fileassocRow struct {
	typ     fileassoc.Type
	ours    bool // whether Godiff is the default application
	appName string
	appID   string
	err     error
	busy    bool
}

// fileassocWindow is the window choosing which types of file open with
// Godiff.
type fileassocWindow struct {
	win  *mygo.Window
	rows []fileassocRow
	// types are the rows' types, apart from the rows so that the goroutines
	// reading them off the main thread do not touch the rows the window
	// draws.
	types []fileassoc.Type
	// own is the bundle identifier of the running app, "" outside one.
	own string
}

var (
	fileassocMu  sync.Mutex
	fileassocWin *fileassocWindow
)

// showFileAssociations opens the default file types window, or brings it
// to the front.
func showFileAssociations() {
	fileassocMu.Lock()
	defer fileassocMu.Unlock()
	if fileassocWin != nil && fileassocWin.win != nil && !fileassocWin.win.IsDestroyed() {
		fileassocWin.win.Show()
		fileassocWin.win.Focus()
		return
	}
	a := newFileassocWindow()
	fileassocWin = a
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         locales.FileAssocTitle(),
		Width:         560,
		Height:        620,
		MinWidth:      420,
		MinHeight:     320,
		TitleBarStyle: mygo.TitleBarHiddenInset,
		Content:       ui.View(a.view),
	})
	a.win.OnClosed(func() {
		fileassocMu.Lock()
		fileassocWin = nil
		fileassocMu.Unlock()
	})
	go a.refresh()
}

// newFileassocWindow makes the state of the default file types window.
// The rows start busy: the application the system opens a type with is
// not known until it is read, and a row that is not read must not be
// changed, as the application to hand the type back to would be lost.
func newFileassocWindow() *fileassocWindow {
	types := fileassoc.Types()
	a := &fileassocWindow{own: ownBundleID(), rows: make([]fileassocRow, len(types)), types: types}
	for i, t := range types {
		a.rows[i] = fileassocRow{typ: t, busy: true}
	}
	return a
}

// refresh reads the current default application of each type, in the
// background: the rows belong to the main thread.
func (a *fileassocWindow) refresh() {
	for i := range a.rows {
		a.refreshRow(i)
	}
}

// refreshRow reads the current default application of the row at i.
func (a *fileassocWindow) refreshRow(i int) {
	cur, err := currentDefaultApp(a.types[i])
	a.update(func() {
		r := &a.rows[i]
		r.busy = false
		if err != nil {
			r.err = err
			return
		}
		r.appName, r.appID = cur.name, cur.id
		r.ours = cur.id != "" && a.own != "" && strings.EqualFold(cur.id, a.own)
		r.err = nil
	})
}

// update runs fn on the main thread, then draws the window again: at once
// in tests, which have no window.
func (a *fileassocWindow) update(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(func() {
		fn()
		a.win.Invalidate()
	})
}

// async runs fn on a goroutine of its own, or at once in tests, which have
// no window.
func (a *fileassocWindow) async(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	go fn()
}

// invalidate draws the window again, when it has one.
func (a *fileassocWindow) invalidate() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

// toggle changes the default application of the type of the row at i, in
// the background: Godiff when it was not, the application Godiff replaced
// when it was.
func (a *fileassocWindow) toggle(i int) {
	if i < 0 || i >= len(a.rows) {
		return
	}
	r := &a.rows[i]
	if r.busy {
		return
	}
	if a.own == "" {
		mygo.Dialog.Error(locales.FileAssocTitle(), locales.FileAssocUnavailable())
		return
	}
	r.busy = true
	a.invalidate()
	t := r.typ
	makeDefault := !r.ours
	prev := state.FileHandler(t.Ext[0])
	if r.appID != "" && !strings.EqualFold(r.appID, a.own) {
		// The application the system opens the type with now, which wins
		// over the one remembered before, in case another app took the
		// place from the system's settings since.
		prev = config.FileHandler{ID: r.appID, Name: r.appName}
	}
	own := a.own
	ownName := mygo.App.Name()
	a.async(func() {
		var err error
		if makeDefault {
			if prev.ID != "" {
				state.SetFileHandler(t.Ext[0], prev)
			}
			err = setDefaultHandler(t, own)
		} else if prev.ID == "" {
			err = fmt.Errorf("%s", locales.FileAssocNoPrevious(t.Ext[0]))
		} else {
			err = setDefaultHandler(t, prev.ID)
			if err == nil {
				state.SetFileHandler(t.Ext[0], config.FileHandler{})
			}
		}
		// The window takes the application it just chose rather than
		// reading it back: Launch Services keeps the handler it read in
		// this process for a while.
		a.update(func() {
			row := &a.rows[i]
			row.busy = false
			if err == nil {
				if makeDefault {
					row.ours, row.appName, row.appID = true, ownName, own
				} else {
					row.ours, row.appName, row.appID = false, prev.Name, prev.ID
				}
			}
			row.err = err
		})
	})
}

// view draws the default file types window: the types with their current
// default application, and whether Godiff is it.
func (a *fileassocWindow) view(c *ui.Context) {
	applyUIType(c)
	t := c.Theme()
	pal := paletteFor(t)
	c.Root().Background(pal.appBg)
	bar := c.TitleBar()
	ui.Box(c).Height(max(bar.Height, 40)).DragWindow().FillWidth()
	ui.Column(c).Grow(1).Children(func() {
		ui.Text(c, locales.FileAssocTitle()).FontSize(uiSize(17)).FontWeight(600).Padding(16, 18, 6)
		ui.Text(c, locales.FileAssocDetail()).FontSize(uiSize(13)).TextColor(t.TextMuted).Padding(0, 18, 10)
		if a.own == "" {
			ui.Text(c, locales.FileAssocUnavailable()).FontSize(uiSize(12)).TextColor(pal.delText).Padding(0, 18, 10)
		}
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(2, 12, 12).Gap(1).Children(func() {
				for i := range a.rows {
					a.row(c, pal, i)
				}
			})
		})
		ui.Row(c).Padding(12, 18, 14).Gap(8).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(pal.cardBorder).Children(func() {
			ui.Spacer(c)
			if ui.PrimaryButton(c, locales.FileAssocDone()).Clicked() {
				closeFileAssoc(a)
			}
		})
	})
}

// row draws the row of the type at i: the check box Godiff is the default
// application for it, its name and extensions, and the current default.
func (a *fileassocWindow) row(c *ui.Context, pal *palette, i int) {
	t := c.Theme()
	r := &a.rows[i]
	on := r.ours
	b := ui.CheckboxBase(c, &on).Gap(8).Height(34).Padding(0, 10).Radius(7).Shrink(0).
		Label(r.typ.Name).Cursor(ui.CursorPointer).Disabled(a.own == "")
	b.OnClick(func() { a.toggle(i) })
	if b.Hovered() && a.own != "" {
		b.Background(pal.hover)
	}
	b.Children(func() {
		box := ui.Box(c).Size(16, 16).Radius(4).Center()
		if r.ours {
			box.Background(t.Accent).Children(func() {
				ui.Icon(c, iconCheck).FontSize(uiSize(12)).TextColor(t.AccentText)
			})
		} else {
			box.Border(1.5, colBorder)
		}
		ui.Column(c).Gap(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, r.typ.Name).FontSize(uiSize(13)).SingleLine()
			ui.Text(c, "."+strings.Join(r.typ.Ext, ", .")).FontSize(uiSize(11)).TextColor(t.TextMuted).SingleLine()
		})
		ui.Spacer(c)
		switch {
		case r.busy:
			ui.Text(c, locales.LoadingDots()).FontSize(uiSize(12)).TextColor(t.TextMuted)
		case r.err != nil:
			ui.Text(c, r.err.Error()).FontSize(uiSize(12)).TextColor(pal.delText).SingleLine().
				MaxWidth(240).Tooltip(r.err.Error())
		case r.appName != "":
			ui.Text(c, locales.FileAssocCurrent(r.appName)).FontSize(uiSize(12)).TextColor(t.TextMuted).SingleLine().
				MaxWidth(240).Tooltip(locales.FileAssocCurrent(r.appName))
		default:
			ui.Text(c, locales.FileAssocNoApp()).FontSize(uiSize(12)).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// closeFileAssoc closes the default file types window.
func closeFileAssoc(a *fileassocWindow) {
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Close()
	}
}
