package app

import (
	"fmt"
	"strings"
	"sync"

	"github.com/easyx-dev/godiff/internal/config"
	"github.com/easyx-dev/godiff/internal/fileassoc"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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

// fileassocItem is a row of the default file types window, as it shows.
type fileassocItem struct {
	name    string
	ext     string
	ours    bool
	busy    bool
	err     string
	hasErr  bool
	appName string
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
	// itemsV is the rows as the view draws them.
	itemsV *ui.Signal[[]fileassocItem]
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
	a := &fileassocWindow{own: ownBundleID(), rows: make([]fileassocRow, len(types)), types: types,
		itemsV: ui.NewSignalFunc([]fileassocItem(nil), nil)}
	for i, t := range types {
		a.rows[i] = fileassocRow{typ: t, busy: true}
	}
	a.publish()
	return a
}

// publish gives the window's rows to the view.
func (a *fileassocWindow) publish() {
	items := make([]fileassocItem, 0, len(a.rows))
	for _, r := range a.rows {
		it := fileassocItem{name: r.typ.Name, ext: "." + strings.Join(r.typ.Ext, ", ."), ours: r.ours,
			busy: r.busy, appName: r.appName}
		if r.err != nil {
			it.hasErr = true
			it.err = r.err.Error()
		}
		items = append(items, it)
	}
	a.itemsV.Set(items)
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
			a.publish()
			return
		}
		r.appName, r.appID = cur.name, cur.id
		r.ours = cur.id != "" && a.own != "" && strings.EqualFold(cur.id, a.own)
		r.err = nil
		a.publish()
	})
}

// update runs fn on the main thread, or at once in tests, which have no
// window.
func (a *fileassocWindow) update(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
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

// indexOf names the row of a type.
func (a *fileassocWindow) indexOf(name string) int {
	for i := range a.rows {
		if a.rows[i].typ.Name == name {
			return i
		}
	}
	return -1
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
	a.publish()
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
			a.publish()
		})
	})
}

// view draws the default file types window: the types with their current
// default application, and whether Godiff is it.
func (a *fileassocWindow) view() {
	c := ui.Current()
	applyUIType(c)
	c.Root().Style(s.Background(pal.appBg))
	ui.Box().Style(s.Height(titleBarHeight()), s.Width(s.Fill)).DragWindow()
	ui.Column().Style(s.Grow(1)).Children(func() {
		ui.Text(locales.FileAssocTitle()).Style(s.FontSize(uiSize(17)), s.FontWeight(s.Semibold), s.Padding(16, 18, 6))
		ui.Text(locales.FileAssocDetail()).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted), s.Padding(0, 18, 10))
		ui.Show(func() bool { return a.own == "" }, func() {
			ui.Text(locales.FileAssocUnavailable()).Style(s.FontSize(uiSize(12)), s.TextColor(pal.delText), s.Padding(0, 18, 10))
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Padding(2, 12, 12), s.Gap(1)).Children(func() {
				ui.For(a.itemsV, func(it fileassocItem) string { return it.name }, func(it fileassocItem) {
					a.row(it)
				})
			})
		})
		ui.Row().Style(s.Padding(12, 18, 14), s.Gap(8), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(pal.cardBorder)).Children(func() {
			ui.Spacer()
			ui.PrimaryButton(locales.FileAssocDone()).OnClick(func() { closeFileAssoc(a) })
		})
	})
}

// row draws the row of a type: the check box Godiff is the default
// application for it, its name and extensions, and the current default.
func (a *fileassocWindow) row(it fileassocItem) {
	on := ui.NewSignal(it.ours)
	b := ui.CheckboxBase(on).Style(s.Gap(8), s.Height(34), s.Padding(0, 10), s.Radius(7), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.hover))).Label(it.name).Disabled(a.own == "")
	b.OnClick(func() {
		if a.own == "" {
			return
		}
		if on.Peek() != it.ours {
			a.toggle(a.indexOf(it.name))
		}
	})
	b.Children(func() {
		box := ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.Align(s.Center), s.Justify(s.Center))
		if it.ours {
			box.Style(s.Background(s.Palette.Accent)).Children(func() {
				ui.Icon(iconCheck).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.AccentText))
			})
		} else {
			box.Style(s.BorderWidth(1.5), s.BorderColor(colBorder))
		}
		ui.Column().Style(s.Gap(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Text(it.name).Style(s.FontSize(uiSize(13)), s.SingleLine(true))
			ui.Text(it.ext).Style(s.FontSize(uiSize(11)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Spacer()
		switch {
		case it.busy:
			ui.Text(locales.LoadingDots()).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted))
		case it.hasErr:
			ui.Text(it.err).Style(s.FontSize(uiSize(12)), s.TextColor(pal.delText), s.SingleLine(true),
				s.MaxWidth(240)).Tooltip(it.err)
		case it.appName != "":
			ui.Text(locales.FileAssocCurrent(it.appName)).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted),
				s.SingleLine(true), s.MaxWidth(240)).Tooltip(locales.FileAssocCurrent(it.appName))
		default:
			ui.Text(locales.FileAssocNoApp()).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}
	})
}

// closeFileAssoc closes the default file types window.
func closeFileAssoc(a *fileassocWindow) {
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Close()
	}
}
