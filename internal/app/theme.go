package app

import (
	"runtime"

	"github.com/egoist/godiff/internal/highlight"
	"github.com/egoist/mygo/ui"
)

// palette is the colors of the review, in the light or the dark: those
// of codiff and of the diff renderer it uses.
type palette struct {
	appBg      ui.Color // behind the cards
	code       ui.Color // the code's own color
	lineNumber ui.Color
	codeBg     ui.Color // the background of the cards
	addBg      ui.Color
	addGutter  ui.Color
	addWord    ui.Color
	addBar     ui.Color
	addText    ui.Color // +N counts
	delBg      ui.Color
	delGutter  ui.Color
	delWord    ui.Color
	delBar     ui.Color
	delText    ui.Color
	emptySide  ui.Color // the side of a split row without a line
	gapBg      ui.Color // "N unmodified lines"
	gapText    ui.Color
	cardBorder ui.Color
	headerBg   ui.Color
	pill       ui.Color // the background of counts and badges
	hover      ui.Color // what is under the pointer
	match      ui.Color // a match of the find bar
	matchNow   ui.Color // the current match
	selected   ui.Color // lines chosen with j and k
	viewed     ui.Color
	ref        ui.Color // commit hashes and generated files
	sidebarBg  ui.Color // the sidebar, where the window's material does not show
	attention  ui.Color // a status with no color of its own
	syntax     [highlight.NumClasses]ui.Color
}

// Chrome colors that read the same in a light or a dark appearance: the
// neutral fills of controls and rows, the blacks of shadows and backdrops,
// and the whites that mark a badge on a filled control.
var (
	colTrack        = ui.RGBA(127, 127, 127, 0.10) // a control's track
	colTrackStrong  = ui.RGBA(127, 127, 127, 0.12) // the sidebar's
	colField        = ui.RGBA(127, 127, 127, 0.12) // a search field
	colChip         = ui.RGBA(127, 127, 127, 0.08) // a chip or row
	colChipBorder   = ui.RGBA(127, 127, 127, 0.12)
	colChipBorder2  = ui.RGBA(127, 127, 127, 0.18) // a group's chip
	colBorderSoft   = ui.RGBA(127, 127, 127, 0.22) // a soft control's outline
	colBorder       = ui.RGBA(127, 127, 127, 0.45) // an unset check box
	colRowHover     = ui.RGBA(127, 127, 127, 0.20) // a row under the pointer
	colHover        = ui.RGBA(127, 127, 127, 0.22) // a control pressed
	colHoverSoft    = ui.RGBA(127, 127, 127, 0.13)
	colChecker      = ui.RGBA(127, 127, 127, 0.12) // an image's transparency
	colOnAccent     = ui.RGBA(255, 255, 255, 0.22) // a badge on a filled control
	colOnAccentSoft = ui.RGBA(255, 255, 255, 0.20)
	colOverlay      = ui.RGBA(0, 0, 0, 0.12) // a dialog's backdrop
	colShadow       = ui.RGBA(0, 0, 0, 0.28)
	colShadowSoft   = ui.RGBA(0, 0, 0, 0.12)
)

var (
	lightPalette = palette{
		appBg:      ui.Hex("#f8f8f6"),
		code:       ui.Hex("#111111"),
		lineNumber: ui.Hex("#9a9a9a"),
		codeBg:     ui.Hex("#ffffff"),
		addBg:      ui.Hex("#e2f7ea"),
		addGutter:  ui.Hex("#d3f3df"),
		addWord:    ui.RGBA(13, 190, 78, 0.20),
		addBar:     ui.Hex("#0dbe4e"),
		addText:    ui.RGB(31, 122, 68),
		delBg:      ui.Hex("#ffe6e8"),
		delGutter:  ui.Hex("#ffd9dc"),
		delWord:    ui.RGBA(255, 46, 63, 0.17),
		delBar:     ui.Hex("#ff2e3f"),
		delText:    ui.RGB(184, 49, 47),
		emptySide:  ui.Hex("#fafafa"),
		gapBg:      ui.Hex("#f4f4f4"),
		gapText:    ui.Hex("#8a8a8a"),
		cardBorder: ui.RGBA(17, 17, 17, 0.10),
		headerBg:   ui.Hex("#ffffff"),
		pill:       ui.RGBA(127, 127, 127, 0.11),
		hover:      ui.RGBA(127, 127, 127, 0.11),
		match:      ui.RGBA(255, 216, 92, 0.65),
		matchNow:   ui.RGBA(255, 176, 46, 0.96),
		selected:   ui.RGBA(61, 135, 245, 0.13),
		viewed:     ui.RGB(31, 122, 68),
		ref:        ui.Hex("#c56e0e"),
		sidebarBg:  ui.Hex("#ebebed"),
		attention:  ui.Hex("#d4a72c"),
	}
	darkPalette = palette{
		appBg:      ui.Hex("#141414"),
		code:       ui.Hex("#c8c8c8"),
		lineNumber: ui.Hex("#6c6c6c"),
		codeBg:     ui.Hex("#1c1c1c"),
		addBg:      ui.Hex("#22382a"),
		addGutter:  ui.Hex("#2a4632"),
		addWord:    ui.RGBA(94, 204, 113, 0.22),
		addBar:     ui.Hex("#5ecc71"),
		addText:    ui.RGB(111, 208, 148),
		delBg:      ui.Hex("#40262a"),
		delGutter:  ui.Hex("#52302f"),
		delWord:    ui.RGBA(255, 103, 98, 0.24),
		delBar:     ui.Hex("#ff6762"),
		delText:    ui.RGB(238, 126, 126),
		emptySide:  ui.Hex("#202020"),
		gapBg:      ui.Hex("#262626"),
		gapText:    ui.Hex("#8a8a8a"),
		cardBorder: ui.RGBA(230, 230, 230, 0.10),
		headerBg:   ui.Hex("#232323"),
		pill:       ui.RGBA(127, 127, 127, 0.16),
		hover:      ui.RGBA(127, 127, 127, 0.16),
		match:      ui.RGBA(255, 216, 92, 0.38),
		matchNow:   ui.RGBA(255, 176, 46, 0.80),
		selected:   ui.RGBA(90, 150, 255, 0.12),
		viewed:     ui.RGB(111, 208, 148),
		ref:        ui.Hex("#eb9a3d"),
		sidebarBg:  ui.Hex("#262628"),
		attention:  ui.Hex("#d4a72c"),
	}
)

func init() {
	// Licht and Dunkel, codiff's themes.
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
	lightPalette.syntax[highlight.Plain] = lightPalette.code
	darkPalette.syntax[highlight.Plain] = darkPalette.code
	for k, v := range light {
		lightPalette.syntax[k] = ui.Hex(v)
	}
	for k, v := range dark {
		darkPalette.syntax[k] = ui.Hex(v)
	}
}

// uiTypeScale is how much larger than the app's own sizes the interface
// is drawn, as of the frame that set it: the type size in effect, against
// the system's own.
var uiTypeScale float32 = 1

// uiThemed is the theme the windows draw with while the settings choose a
// font or a size for the interface: package state, as the settings are.
var uiThemed ui.Theme

// uiFontBase is the type size mygo draws text at without a choice, which
// the app's own sizes are drawn against.
func uiFontBase() float32 {
	if runtime.GOOS == "darwin" {
		return 13
	}
	return 14
}

// uiSize scales a size of the interface, drawn at the system's type size,
// by the one the settings chose: the interface's text and its icons.
func uiSize(n float32) float32 {
	if uiTypeScale == 1 {
		return n
	}
	return n * uiTypeScale
}

// applyUIType makes the frame draw the interface in the font and the type
// size the settings chose, in place of the system's own, and sets the
// scale the app's own sizes follow. Call it before anything is built: the
// root's type reaches every text.
func applyUIType(c *ui.Context) {
	s := cfg.Get()
	if s.UIFontFamily == "" && s.UIFontSize == 0 {
		// The system's own: mygo's theme, which the desktop's text size
		// already scaled.
		uiTypeScale = typeScale(c.Theme().FontSize)
		return
	}
	uiThemed = *c.Theme()
	if s.UIFontFamily != "" {
		uiThemed.Font = s.UIFontFamily
	}
	if s.UIFontSize > 0 {
		// The desktop's own text size multiplies the chosen one, as it
		// does mygo's theme.
		uiThemed.FontSize = float32(s.UIFontSize) * c.Preferences().TextScale
	}
	c.SetTheme(&uiThemed)
	uiTypeScale = typeScale(uiThemed.FontSize)
}

// typeScale is how many times larger than the app's own sizes text of size
// is drawn.
func typeScale(size float32) float32 {
	if size <= 0 {
		return 1
	}
	return size / uiFontBase()
}

func paletteFor(t *ui.Theme) *palette {
	if t.Dark {
		return &darkPalette
	}
	return &lightPalette
}
