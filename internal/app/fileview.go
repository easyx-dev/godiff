package app

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"path/filepath"

	"github.com/easyx-dev/godiff/internal/fileicon"
	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	md "github.com/egoist/mygo/ui/markdown"
)

// filesView is the Files tab's main area: the file the tree chose, in its
// preview or its source.
func (w *window) filesView(c *ui.Context, pal *palette) {
	b := &w.browse
	if b.filePath == "" {
		emptyPanel(c, pal, locales.FilesEmptyTitle(), locales.FilesEmptyDetail(), nil)
		return
	}
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		w.fileViewHeader(c, pal)
		w.fileBody(c, pal)
	})
}

// filePreview reports whether a file shows its preview: a previewable file,
// while the user has not asked for its source, and always for a picture,
// which has no source of its own.
func (w *window) filePreview(path string) bool {
	kind := viewKindOf(path)
	switch {
	case kind == viewImage:
		return true
	case !kind.previewable():
		return false
	}
	return !w.browse.source
}

// fileViewHeader is the bar over the viewer: the file's icon, its name and
// its directory, the preview or the source, and the editor.
func (w *window) fileViewHeader(c *ui.Context, pal *palette) {
	t := c.Theme()
	b := &w.browse
	kind := fileicon.For(b.filePath)
	ui.Row(c).Height(46).Padding(0, 12, 0, 16).Gap(8).Shrink(0).
		BorderWidth(0, 0, 1, 0).BorderColor(pal.cardBorder).Background(pal.headerBg.Alpha(0.6)).Children(func() {
		ui.Icon(c, kind.SVG).FontSize(uiSize(15)).TextColor(kind.Color(t.Dark)).Shrink(0)
		ui.Text(c, filepath.Base(b.filePath)).FontSize(uiSize(14)).FontWeight(600).SingleLine().Shrink(0)
		if dir := path.Dir(b.filePath); dir != "." {
			ui.Text(c, dir).FontSize(uiSize(12)).TextColor(t.TextMuted).SingleLine().Shrink(1).MinWidth(0)
		}
		if f := w.changedFile(b.filePath); f != nil {
			letter := statusColor(f.Status, pal, t)
			ui.Text(c, statusLetter(f)).Font(w.codeFont()).FontSize(uiSize(12)).TextColor(letter).
				Padding(1, 5).Radius(4).Background(pal.pill).Shrink(0).Tooltip(f.Status.Label())
		}
		if viewKindOf(b.filePath) == viewImage && b.imageW > 0 {
			ui.Text(c, fmt.Sprintf("%d × %d", b.imageW, b.imageH)).Font(w.codeFont()).
				FontSize(uiSize(12)).TextColor(t.TextMuted).Shrink(0)
		}
		ui.Spacer(c)
		if viewKindOf(b.filePath).toggle() {
			w.fileModeControl(c, pal)
		}
		if iconButton(c, iconOpen, locales.OpenInEditorTip()).Clicked() {
			w.openInEditor(b.filePath, 0)
		}
	})
}

// toggle reports whether the viewer offers the preview and the source of a
// kind of file: Markdown and HTML are read both ways; a picture and plain
// text are not.
func (k fileView) toggle() bool { return k == viewMarkdown || k == viewWeb }

// fileModeControl switches the viewer between the preview and the source.
func (w *window) fileModeControl(c *ui.Context, pal *palette) {
	t := c.Theme()
	b := &w.browse
	choice := 0
	if b.source {
		choice = 1
	}
	seg := ui.SegmentedBase(c, &choice, 2)
	seg.Track.Padding(2).Gap(2).Radius(8).Background(colTrack).Label(locales.FileViewToggle()).Children(func() {
		for i, name := range []string{locales.FileViewPreview(), locales.FileViewSource()} {
			s := seg.Segment(i).Height(24).Padding(0, 10).Radius(6).Center().Label(name).Tooltip(name).
				TextColor(t.TextMuted).Cursor(ui.CursorPointer)
			if i == choice {
				s.Background(pal.headerBg).Shadow(0, 1, 2, 0, colShadowSoft).TextColor(t.Text)
			}
			s.OnClick(func() { b.source = i == 1 })
			s.Children(func() { ui.Text(c, name).FontSize(uiSize(12)).SingleLine() })
		}
	})
}

// fileBody shows the file: its preview or its source, or why it cannot.
func (w *window) fileBody(c *ui.Context, pal *palette) {
	b := &w.browse
	kind := viewKindOf(b.filePath)
	switch {
	case b.busy:
		ui.Box(c).Grow(1)
	case b.missing:
		w.fileViewNote(c, locales.NoteFileMissing(), nil)
	case b.fileErr != nil:
		w.fileViewNote(c, errorText(b.fileErr), nil)
	case b.binary:
		w.fileViewNote(c, locales.NoteFileBinary(), nil)
	case kind == viewImage:
		w.fileImageView(c, pal)
	case w.filePreview(b.filePath):
		switch kind {
		case viewMarkdown:
			if b.data == nil {
				w.fileViewNote(c, locales.NoteTooLarge(), nil)
				return
			}
			w.fileMarkdownView(c, pal)
		default:
			w.fileWebView(c, pal)
		}
	default:
		if b.data == nil {
			w.fileViewNote(c, locales.NoteTooLarge(), nil)
			return
		}
		uieditor.View(c, w.fileEditorState(c)).Grow(1).FillWidth()
	}
}

// fileViewNote says why a file does not show, with an action under it.
func (w *window) fileViewNote(c *ui.Context, text string, action func()) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
		ui.Column(c).MaxWidth(460).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, text).FontSize(uiSize(14)).TextColor(t.TextMuted).TextAlign(ui.Center).
				Selectable().Cursor(ui.CursorText)
			if action != nil {
				ui.Row(c).Gap(8).Margin(4, 0, 0).Children(action)
			}
		})
	})
}

// fileMarkdownView renders the file's Markdown, in the app's own colors,
// at the size a document reads at, its images loaded from the file's
// directory. The interface's tracking is off, which a document reads
// better without, and which the tables measure their columns without.
func (w *window) fileMarkdownView(c *ui.Context, pal *palette) {
	b := &w.browse
	b.markdown.Theme = w.markdownTheme(c, pal)
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(24, 28, 48, 28).LetterSpacing(0).Children(func() {
			md.View(c, string(b.data), &b.markdown)
		})
	})
}

// markdownTheme is how a document looks: the app's fonts and colors, code
// colored as the diffs are, and a body larger than the interface's own,
// which the reading of a document wants.
func (w *window) markdownTheme(c *ui.Context, pal *palette) *md.Theme {
	t := c.Theme()
	b := &w.browse
	key := fmt.Sprint(t.Font, t.FontSize, t.Accent, w.codeFont(), t.Dark)
	if b.mdTheme != nil && b.mdKey == key {
		return b.mdTheme
	}
	th := md.DefaultTheme(t)
	th.FontSize = float32(math.Round(float64(t.FontSize) * 1.25))
	th.LineHeight = 1.65
	th.BlockSpacing = 0.85
	th.CodeFont = w.codeFont()
	th.CodeSize = 0.9
	th.CodeBlockBackground = t.Text.Alpha(0.05)
	th.CodeColors = editorTheme(pal, t)
	b.mdTheme, b.mdKey = th, key
	return th
}

// fileImageView shows a picture fit in the area, over a checkerboard for
// its transparency. An animated one plays.
func (w *window) fileImageView(c *ui.Context, pal *palette) {
	b := &w.browse
	if b.video == nil && b.image == nil {
		w.fileViewNote(c, locales.NoteNoPreview(), nil)
		return
	}
	ui.Column(c).Grow(1).Padding(20).Children(func() {
		ui.Box(c).Grow(1).Clip().Radius(6).Stripes(colChecker, 8, 8, 45).Children(func() {
			if b.video != nil {
				ui.Video(c, b.video).Fill().Fit(ui.Cover)
				return
			}
			ui.Image(c, b.image).Fill()
		})
	})
}

// fileWebView shows HTML or SVG in the system's web view, which renders it
// as a browser does, its own CSS, pictures and fonts included.
func (w *window) fileWebView(c *ui.Context, pal *palette) {
	b := &w.browse
	if b.wv == nil {
		w.fileViewNote(c, locales.NotePreviewUnavailable(), func() {
			if ui.Button(c, locales.OpenInBrowser()).Clicked() {
				w.openBrowser(b.filePath)
			}
		})
		return
	}
	if b.wvPath != b.abs {
		_ = b.wv.Page().LoadFile(b.abs)
		b.wvPath = b.abs
	}
	ui.WebView(c, b.wv).Grow(1).FillWidth()
}

// ensureWebView makes the window's web view, once, for the files the app
// shows in it. It runs on the main thread outside a build pass: a web view
// is made as its window is made, not as the view is drawn.
func (w *window) ensureWebView() *mygo.WebView {
	b := &w.browse
	if b.wv != nil || w.win == nil || !mygo.WebViewAvailable() {
		return b.wv
	}
	wv, err := w.win.NewWebView(mygo.WebViewOptions{
		BackgroundColor:   "light-dark(#ffffff, #1c1c1c)",
		ScrollToContainer: true,
	})
	if err != nil {
		return nil
	}
	b.wv = wv
	w.invalidate()
	return wv
}

// openBrowser opens a file of the work tree in the system's browser.
func (w *window) openBrowser(path string) {
	abs, err := w.repo.AbsPath(path)
	if err != nil {
		return
	}
	go func() { _ = mygo.Shell.OpenExternal((&url.URL{Scheme: "file", Path: abs}).String()) }()
}
