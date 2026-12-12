package app

import (
	_ "embed"
	"sync"

	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// iconPNG is the app's icon, generated from resources/icon.svg by
// tools/genicon, and embedded so that Windows and Linux windows, and the
// About window, show it wherever the app runs.
//
//go:embed icon.png
var iconPNG []byte

// appIconPNG returns the app's icon as a PNG.
func appIconPNG() []byte { return iconPNG }

// setWindowIcon gives a window its icon, which Windows and Linux show in
// the title bar and taskbar; macOS carries the bundle's instead.
func setWindowIcon(win *mygo.Window) {
	if png := appIconPNG(); png != nil {
		win.SetIcon(png)
	}
}

// setDockIcon replaces the Dock icon on macOS, where a development build
// would otherwise show the terminal's.
func setDockIcon() {
	if png := appIconPNG(); png != nil {
		mygo.App.Dock.SetIcon(png)
	}
}

// about is the window saying what the app is, with its icon.
type about struct {
	bitmap *ui.Bitmap
}

var (
	aboutMu  sync.Mutex
	aboutWin *mygo.Window
)

// showAbout opens the About window, or brings it to the front.
func showAbout() {
	aboutMu.Lock()
	defer aboutMu.Unlock()
	if aboutWin != nil && !aboutWin.IsDestroyed() {
		aboutWin.Show()
		aboutWin.Focus()
		return
	}
	a := &about{}
	if png := appIconPNG(); png != nil {
		if b, err := ui.DecodeBitmap(png); err == nil {
			a.bitmap = b
		}
	}
	aboutWin = mygo.NewWindow(mygo.WindowOptions{
		Title:         locales.AboutTitle(),
		Width:         360,
		Height:        330,
		MinWidth:      320,
		MinHeight:     280,
		TitleBarStyle: mygo.TitleBarHiddenInset,
		Content:       ui.View(a.view),
	})
	aboutWin.OnClosed(func() {
		aboutMu.Lock()
		aboutWin = nil
		aboutMu.Unlock()
	})
}

func closeAbout() {
	aboutMu.Lock()
	defer aboutMu.Unlock()
	if aboutWin != nil && !aboutWin.IsDestroyed() {
		aboutWin.Close()
	}
}

func (a *about) view(c *ui.Context) {
	applyUIType(c)
	t := c.Theme()
	pal := paletteFor(t)
	c.Root().Background(pal.appBg)
	bar := c.TitleBar()
	ui.Box(c).Height(max(bar.Height, 40)).DragWindow().FillWidth()
	version := mygo.App.Version()
	if version == "" {
		version = "0.7.0"
	}
	ui.Column(c).Grow(1).Center().Gap(8).Padding(8, 24, 20).Children(func() {
		if a.bitmap != nil {
			ui.Image(c, a.bitmap).Size(96, 96)
		} else {
			ui.Icon(c, iconFileDiff).FontSize(uiSize(48)).TextColor(t.TextMuted)
		}
		ui.Text(c, "Godiff").FontSize(uiSize(18)).Margin(2, 0, 0)
		ui.Text(c, locales.AboutVersion(version)).FontSize(uiSize(13)).TextColor(t.TextMuted)
		ui.Text(c, locales.AboutBlurb()).FontSize(uiSize(13)).TextColor(t.TextMuted).
			TextAlign(ui.Center).MaxWidth(280)
		ui.Text(c, locales.AboutCopyright()).FontSize(uiSize(12)).TextColor(t.TextMuted).Margin(2, 0, 0)
		if ui.Button(c, locales.AboutClose()).Clicked() {
			closeAbout()
		}
	})
}
