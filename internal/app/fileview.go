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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	md "github.com/egoist/mygo/ui/markdown"
)

// filesView is the Files tab's main area: the file the tree chose, in its
// preview or its source.
func (w *window) filesView(c *ui.Context) {
	b := &w.browse
	ui.DynamicOn(b.filePathV.Get, func(p string) {
		if p == "" {
			emptyPanel(func() string { return locales.FilesEmptyTitle() }, func() string { return locales.FilesEmptyDetail() }, nil)
			return
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			w.fileViewHeader(c)
			w.fileBody(c)
		})
	})
}

// filePreview reports whether a file shows its preview: a previewable file,
// while the user has not asked for its source, and always for a picture,
// which has no source of its own.
func (w *window) filePreview(kind fileView, source bool) bool {
	switch {
	case kind == viewImage:
		return true
	case !kind.previewable():
		return false
	}
	return !source
}

// fileViewHeader is the bar over the viewer: the file's icon, its name and
// its directory, the preview or the source, and the editor.
func (w *window) fileViewHeader(c *ui.Context) {
	b := &w.browse
	filePath := b.filePath
	kind := fileicon.For(filePath)
	ui.Row().Style(s.Height(46), s.Padding(0, 12, 0, 16), s.Gap(8), s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.cardBorder), s.Background(pal.headerBg.Alpha(0.6))).Children(func() {
		ui.Icon(kind.SVG).Style(s.FontSize(uiSize(15)), s.TextColor(kind.Color), s.NoShrink(true))
		ui.Text(filepath.Base(filePath)).Style(s.FontSize(uiSize(14)), s.FontWeight(s.Semibold), s.SingleLine(true), s.NoShrink(true))
		if dir := path.Dir(filePath); dir != "." {
			ui.Text(dir).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		}
		if f := w.changedFile(filePath); f != nil {
			ui.Text(statusLetter(f)).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(statusColor(f.Status)),
				s.Padding(1, 5), s.Radius(4), s.Background(pal.pill), s.NoShrink(true)).Tooltip(f.Status.Label())
		}
		if viewKindOf(filePath) == viewImage {
			ui.Show(func() bool {
				sz := b.sizeV.Get()
				return sz[0] > 0
			}, func() {
				ui.Text(func() string {
					sz := b.sizeV.Get()
					return fmt.Sprintf("%d × %d", sz[0], sz[1])
				}).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			})
		}
		ui.Spacer()
		if viewKindOf(filePath).toggle() {
			w.fileModeControl(c)
		}
		iconButton(iconOpen, locales.OpenInEditorTip()).OnClick(func() { w.openInEditor(filePath, 0) })
	})
}

// toggle reports whether the viewer offers the preview and the source of a
// kind of file: Markdown and HTML are read both ways; a picture and plain
// text are not.
func (k fileView) toggle() bool { return k == viewMarkdown || k == viewWeb }

// fileModeControl switches the viewer between the preview and the source.
func (w *window) fileModeControl(c *ui.Context) {
	b := &w.browse
	initial := 0
	if b.source {
		initial = 1
	}
	choice := ui.NewSignal(initial)
	seg := ui.SegmentedBase(choice)
	seg.Group.Style(s.Padding(2), s.Gap(2), s.Radius(8), s.Background(colTrack)).Label(locales.FileViewToggle()).Children(func() {
		for _, name := range []string{locales.FileViewPreview(), locales.FileViewSource()} {
			seg.Segment().Style(s.Height(24), s.Padding(0, 10), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Checked(s.Background(s.Palette.Surface), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadowSoft}), s.TextColor(s.Palette.Text)), s.Hover(s.Background(colChip))).Label(name).Tooltip(name).Children(func() {
				ui.Text(name).Style(s.FontSize(uiSize(12)), s.SingleLine(true))
			})
		}
	})
	ui.Watch(choice.Get, func(v, prev int) {
		want := v == 1
		if want != b.source {
			b.source = want
			w.publishFileBody()
		}
	})
}

// fileBody shows the file: its preview or its source, or why it cannot.
func (w *window) fileBody(c *ui.Context) {
	b := &w.browse
	ui.DynamicOn(b.bodyV.Get, func(k fileBodyKey) {
		switch {
		case k.busy:
			ui.Box().Style(s.Grow(1))
		case k.missing:
			w.fileViewNote(locales.NoteFileMissing(), nil)
		case k.fileErr:
			w.fileViewNote(errorText(b.fileErr), nil)
		case k.binary:
			w.fileViewNote(locales.NoteFileBinary(), nil)
		case k.kind == viewImage:
			w.fileImageView(k)
		case w.filePreview(k.kind, k.source):
			switch k.kind {
			case viewMarkdown:
				if !k.hasData {
					w.fileViewNote(locales.NoteTooLarge(), nil)
					return
				}
				w.fileMarkdownView(c)
			default:
				w.fileWebView(c, k.wv)
			}
		default:
			if !k.hasData {
				w.fileViewNote(locales.NoteTooLarge(), nil)
				return
			}
			ui.DynamicOn(w.viewerKey, func(key string) {
				uieditor.View(w.fileEditorState(c)).Style(s.Grow(1), s.Width(s.Fill))
			})
		}
	})
}

// editorKey identifies the font, the settings and the appearance the
// editor's options are set from: the editor is made again as they change.
func (w *window) viewerKey() string {
	st := settingsV.Get()
	t := ui.Current().Theme()
	return fmt.Sprint(w.codeFont(), w.codeSize(), w.lineHeight(), st.WordWrap, st.ShowWhitespace, t.Dark, t.Accent)
}

// fileViewNote says why a file does not show, with an action under it.
func (w *window) fileViewNote(text string, action func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Column().Style(s.MaxWidth(460), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(text).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.Cursor(s.CursorText)).Selectable()
			if action != nil {
				ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0)).Children(action)
			}
		})
	})
}

// markdownKey identifies the look the document is drawn in: it is made
// again as the theme changes.
func (w *window) markdownKey() string {
	t := ui.Current().Theme()
	return fmt.Sprint(t.Font, t.FontSize, t.Accent, t.Dark, w.codeFont())
}

// fileMarkdownView renders the file's Markdown, in the app's own colors,
// at the size a document reads at, its images loaded from the file's
// directory. The interface's tracking is off, which a document reads
// better without, and which the tables measure their columns without.
func (w *window) fileMarkdownView(c *ui.Context) {
	b := &w.browse
	ui.DynamicOn(w.markdownKey, func(key string) {
		b.markdown.Theme = w.markdownTheme(c)
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Padding(24, 28, 48, 28), s.LetterSpacing(0)).Children(func() {
				md.View(string(b.data), &b.markdown)
			})
		})
	})
}

// markdownTheme is how a document looks: the app's fonts and colors, code
// colored as the diffs are, and a body larger than the interface's own,
// which the reading of a document wants.
func (w *window) markdownTheme(c *ui.Context) *md.Theme {
	// The document is made again as the theme changes (markdownKey).
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	th := md.DefaultTheme(t)
	th.FontSize = float32(math.Round(float64(t.FontSize) * 1.25))
	th.LineHeight = 1.65
	th.BlockSpacing = 0.85
	th.CodeFont = w.codeFont()
	th.CodeSize = 0.9
	th.CodeBlockBackground = t.Text.Alpha(0.05)
	th.CodeColors = markdownCodeColors()
	return th
}

// fileImageView shows a picture fit in the area, over a checkerboard for
// its transparency. An animated one plays.
func (w *window) fileImageView(k fileBodyKey) {
	b := &w.browse
	if b.video == nil && b.image == nil {
		w.fileViewNote(locales.NoteNoPreview(), nil)
		return
	}
	ui.Column().Style(s.Grow(1), s.Padding(20)).Children(func() {
		ui.Box().Style(s.Grow(1), s.Overflow(s.Clip), s.Radius(6), ui.GradientFill(ui.Stripes{Color: colChecker, Width: 8, Gap: 8, Angle: 45})).Children(func() {
			if b.video != nil {
				ui.Video(b.video).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				return
			}
			ui.Image(b.image).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

// fileWebView shows HTML or SVG in the system's web view, which renders it
// as a browser does, its own CSS, pictures and fonts included.
func (w *window) fileWebView(c *ui.Context, haveWV bool) {
	b := &w.browse
	if b.wv == nil || !haveWV {
		w.fileViewNote(locales.NotePreviewUnavailable(), func() {
			ui.Button(locales.OpenInBrowser()).OnClick(func() { w.openBrowser(b.filePath) })
		})
		return
	}
	if b.wvPath != b.abs {
		_ = b.wv.Page().LoadFile(b.abs)
		b.wvPath = b.abs
	}
	ui.WebView(b.wv).Style(s.Grow(1), s.Width(s.Fill))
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
	w.publishFileBody()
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
