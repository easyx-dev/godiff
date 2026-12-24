package app

import (
	"runtime"

	"github.com/easyx-dev/godiff/internal/highlight"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// palette is the colors of the review. Each color names a light and a
// dark one, so that it follows the appearance of the window it shows in.
type palette struct {
	appBg      s.Color // behind the cards
	code       s.Color // the code's own color
	lineNumber s.Color
	codeBg     s.Color // the background of the cards
	addBg      s.Color
	addGutter  s.Color
	addWord    s.Color
	addBar     s.Color
	addText    s.Color // +N counts
	delBg      s.Color
	delGutter  s.Color
	delWord    s.Color
	delBar     s.Color
	delText    s.Color
	emptySide  s.Color // the side of a split row without a line
	gapBg      s.Color // "N unmodified lines"
	gapText    s.Color
	cardBorder s.Color
	headerBg   s.Color
	pill       s.Color // the background of counts and badges
	hover      s.Color // what is under the pointer
	match      s.Color // a match of the find bar
	matchNow   s.Color // the current match
	selected   s.Color // lines chosen with j and k
	viewed     s.Color
	ref        s.Color // commit hashes and generated files
	sidebarBg  s.Color // the sidebar, where the window's material does not show
	attention  s.Color // a status with no color of its own
	syntax     [highlight.NumClasses]s.Color
}

// Chrome colors that read the same in a light or a dark appearance: the
// neutral fills of controls and rows, the blacks of shadows and backdrops,
// and the whites that mark a badge on a filled control.
var (
	colTrack        = s.RGBA(127, 127, 127, 0.10) // a control's track
	colTrackStrong  = s.RGBA(127, 127, 127, 0.12) // the sidebar's
	colField        = s.RGBA(127, 127, 127, 0.12) // a search field
	colChip         = s.RGBA(127, 127, 127, 0.08) // a chip or row
	colChipBorder   = s.RGBA(127, 127, 127, 0.12)
	colChipBorder2  = s.RGBA(127, 127, 127, 0.18) // a group's chip
	colBorderSoft   = s.RGBA(127, 127, 127, 0.22) // a soft control's outline
	colBorder       = s.RGBA(127, 127, 127, 0.45) // an unset check box
	colRowHover     = s.RGBA(127, 127, 127, 0.20) // a row under the pointer
	colHover        = s.RGBA(127, 127, 127, 0.22) // a control pressed
	colHoverSoft    = s.RGBA(127, 127, 127, 0.13)
	colChecker      = s.RGBA(127, 127, 127, 0.12) // an image's transparency
	colOnAccent     = s.RGBA(255, 255, 255, 0.22) // a badge on a filled control
	colOnAccentSoft = s.RGBA(255, 255, 255, 0.20)
	colOverlay      = s.RGBA(0, 0, 0, 0.12) // a dialog's backdrop
	colShadow       = s.RGBA(0, 0, 0, 0.28)
	colShadowSoft   = s.RGBA(0, 0, 0, 0.12)
)

// pal is the colors of the review.
var pal = palette{
	appBg:      s.LightDark(s.Hex("#f8f8f6"), s.Hex("#141414")),
	code:       s.LightDark(s.Hex("#111111"), s.Hex("#c8c8c8")),
	lineNumber: s.LightDark(s.Hex("#9a9a9a"), s.Hex("#6c6c6c")),
	codeBg:     s.LightDark(s.Hex("#ffffff"), s.Hex("#1c1c1c")),
	addBg:      s.LightDark(s.Hex("#e2f7ea"), s.Hex("#22382a")),
	addGutter:  s.LightDark(s.Hex("#d3f3df"), s.Hex("#2a4632")),
	addWord:    s.LightDark(s.RGBA(13, 190, 78, 0.20), s.RGBA(94, 204, 113, 0.22)),
	addBar:     s.LightDark(s.Hex("#0dbe4e"), s.Hex("#5ecc71")),
	addText:    s.LightDark(s.RGB(31, 122, 68), s.RGB(111, 208, 148)),
	delBg:      s.LightDark(s.Hex("#ffe6e8"), s.Hex("#40262a")),
	delGutter:  s.LightDark(s.Hex("#ffd9dc"), s.Hex("#52302f")),
	delWord:    s.LightDark(s.RGBA(255, 46, 63, 0.17), s.RGBA(255, 103, 98, 0.24)),
	delBar:     s.LightDark(s.Hex("#ff2e3f"), s.Hex("#ff6762")),
	delText:    s.LightDark(s.RGB(184, 49, 47), s.RGB(238, 126, 126)),
	emptySide:  s.LightDark(s.Hex("#fafafa"), s.Hex("#202020")),
	gapBg:      s.LightDark(s.Hex("#f4f4f4"), s.Hex("#262626")),
	gapText:    s.LightDark(s.Hex("#8a8a8a"), s.Hex("#8a8a8a")),
	cardBorder: s.LightDark(s.RGBA(17, 17, 17, 0.10), s.RGBA(230, 230, 230, 0.10)),
	headerBg:   s.LightDark(s.Hex("#ffffff"), s.Hex("#232323")),
	pill:       s.LightDark(s.RGBA(127, 127, 127, 0.11), s.RGBA(127, 127, 127, 0.16)),
	hover:      s.LightDark(s.RGBA(127, 127, 127, 0.11), s.RGBA(127, 127, 127, 0.16)),
	match:      s.LightDark(s.RGBA(255, 216, 92, 0.65), s.RGBA(255, 216, 92, 0.38)),
	matchNow:   s.LightDark(s.RGBA(255, 176, 46, 0.96), s.RGBA(255, 176, 46, 0.80)),
	selected:   s.LightDark(s.RGBA(61, 135, 245, 0.13), s.RGBA(90, 150, 255, 0.12)),
	viewed:     s.LightDark(s.RGB(31, 122, 68), s.RGB(111, 208, 148)),
	ref:        s.LightDark(s.Hex("#c56e0e"), s.Hex("#eb9a3d")),
	sidebarBg:  s.LightDark(s.Hex("#ebebed"), s.Hex("#262628")),
	attention:  s.LightDark(s.Hex("#d4a72c"), s.Hex("#d4a72c")),
}

func init() {
	// The colors the code is painted with, light and dark.
	light := map[highlight.Class]string{
		highlight.Comment: "#919191", highlight.Preproc: "#adadad", highlight.Keyword: "#352de3",
		highlight.Type: "#c56e0e", highlight.LangConst: "#626fc9", highlight.Function: "#284181",
		highlight.ClassName: "#bb28c7", highlight.Exception: "#f93232", highlight.Number: "#dd3c2f",
		highlight.String: "#00a33f", highlight.Escape: "#00a33f", highlight.Regexp: "#699d36",
		highlight.Tag: "#0072c8", highlight.Attribute: "#0072c8", highlight.Property: "#444444",
		highlight.Heading: "#111111", highlight.Inserted: "#1a7f37", highlight.Deleted: "#c4232e",
	}
	dark := map[highlight.Class]string{
		highlight.Comment: "#919191", highlight.Preproc: "#adadad", highlight.Keyword: "#6a93cf",
		highlight.Type: "#eb9a3d", highlight.LangConst: "#7b8cfd", highlight.Function: "#7b8cfd",
		highlight.ClassName: "#f06efb", highlight.Exception: "#f93232", highlight.Number: "#db584d",
		highlight.String: "#52ce81", highlight.Escape: "#52ce81", highlight.Regexp: "#699d36",
		highlight.Tag: "#6a93cf", highlight.Attribute: "#6a93cf", highlight.Property: "#c8c8c8",
		highlight.Heading: "#e8e8e8", highlight.Inserted: "#56d364", highlight.Deleted: "#ff7b72",
	}
	pal.syntax[highlight.Plain] = pal.code
	for k, l := range light {
		pal.syntax[k] = s.LightDark(s.Hex(l), s.Hex(dark[k]))
	}
}

// uiFontBase is the type size mygo draws text at without a choice, which
// the app's own sizes are drawn against.
func uiFontBase() float32 {
	if runtime.GOOS == "darwin" {
		return 13
	}
	return 14
}

// typeScale is how many times larger than the app's own sizes text of size
// is drawn.
func typeScale(size float32) float32 {
	if size <= 0 {
		return 1
	}
	return size / uiFontBase()
}

// uiSize is a size of the interface's text and icons, at n with the
// system's type size, scaled by the type size in effect: a binding, for
// the style attribute that takes it, so that it follows the theme.
func uiSize(n float32) func() float32 {
	return func() float32 { return n * typeScale(ui.Current().Theme().FontSize) }
}

// themeFor returns the theme the window draws with under the settings s,
// over the theme base: nil for the system's own, which the desktop's text
// size already scaled.
func themeFor(base *ui.Theme, s Settings, prefs ui.Preferences) *ui.Theme {
	if s.UIFontFamily == "" && s.UIFontSize == 0 {
		return nil
	}
	t := *base
	if s.UIFontFamily != "" {
		t.Font = s.UIFontFamily
	}
	if s.UIFontSize > 0 {
		// The desktop's own text size multiplies the chosen one, as it
		// does mygo's theme.
		t.FontSize = float32(s.UIFontSize) * prefs.TextScale
	}
	return &t
}

// applyUIType gives the window the theme the settings chose: the font and
// the type size of the interface, over the system's own themes, in the
// light and the dark, which the window keeps following. It follows
// settingsV: it runs again as the settings change.
func applyUIType(c *ui.Context) {
	ui.Effect(func() {
		s := settingsV.Get()
		if s.UIFontFamily == "" && s.UIFontSize == 0 {
			c.SetThemes(nil, nil)
			return
		}
		prefs := c.Preferences()
		c.SetThemes(themeFor(ui.LightTheme(), s, prefs), themeFor(ui.DarkTheme(), s, prefs))
	})
}
