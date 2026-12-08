package app

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/easyx-dev/godiff/locales"
	"github.com/egoist/mygo/ui"
)

// The language settings, as the settings page shows them.
const (
	langAuto = "auto"
	langZh   = "zh"
	langEn   = "en"
)

// monospacedFonts lists the families the code font may take. The system's
// list takes a while to gather, so it is kept.
var (
	fontsOnce   sync.Once
	fontsList   []string // the monospaced families
	uiFontsList []string
)

func monospacedFonts() []string {
	fontsOnce.Do(collectFonts)
	return fontsList
}

// uiFamilies lists the families the interface's font may take, the
// system's own left out.
func uiFamilies() []string {
	fontsOnce.Do(collectFonts)
	return uiFontsList
}

// collectFonts gathers the families once: the monospaced ones for the
// code, and all of them for the interface.
func collectFonts() {
	for _, f := range ui.FontFamilies() {
		if f.Monospaced {
			fontsList = append(fontsList, f.Name)
		}
		uiFontsList = append(uiFontsList, f.Name)
	}
}

// openSettings shows the settings page, its inputs taking the settings as
// they are now.
func (w *window) openSettings() {
	s := cfg.Get()
	w.settingsFont = locales.FontDefault()
	if s.CodeFontFamily != "" {
		w.settingsFont = s.CodeFontFamily
	}
	w.settingsSize = float64(s.CodeFontSize)
	w.settingsLine = float64(w.lineHeight())
	w.settingsLang = languageLabel(s.Language)
	w.settingsWrap = s.WordWrap
	w.settingsSpace = s.ShowWhitespace
	w.settingsFonts = monospacedFonts()
	w.settingsUIFonts = uiFamilies()
	w.settingsUIFont = locales.FontSystem()
	if s.UIFontFamily != "" {
		w.settingsUIFont = s.UIFontFamily
	}
	w.settingsUISize = float64(uiFontBase())
	if s.UIFontSize != 0 {
		w.settingsUISize = float64(s.UIFontSize)
	}
	w.settingsOpen = true
}

// languageLabel names a language setting as the select shows it, and
// languageValue is the setting of a name.
func languageLabel(lang string) string {
	switch lang {
	case langAuto:
		return locales.LanguageSystem()
	case langEn:
		return locales.LanguageEnglish()
	default:
		return locales.LanguageChinese()
	}
}

func languageValue(label string) string {
	switch label {
	case locales.LanguageSystem():
		return langAuto
	case locales.LanguageEnglish():
		return langEn
	default:
		return langZh
	}
}

// settingsControl is the width the settings form's segmented controls and
// selects share, so that they line up.
const settingsControl = 300

// settingsPage shows the settings page while it is open: the settings in a
// form, grouped by what they change, with the actions at its foot.
func (w *window) settingsPage(c *ui.Context) {
	if !w.settingsOpen {
		return
	}
	pal := paletteFor(c.Theme())
	// The dialog keeps its actions in the window, however tall the type
	// makes its fields.
	_, h := c.Size()
	ui.DialogBase(c, &w.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(colOverlay)
		panel.Width(520).MaxHeight(h-64).Radius(16).Background(pal.headerBg).Border(1, pal.cardBorder).
			Shadow(0, 20, 60, 0, colShadow).Clip().Label(locales.SettingsTitle())
		ui.Column(c).Children(func() {
			ui.Text(c, locales.SettingsTitle()).FontSize(uiSize(17)).Padding(16, 18, 12)
			ui.Scroll(c).MaxHeight(max(160, h-180)).Children(func() {
				ui.Form(c, func() {
					ui.Fieldset(c, locales.SettingsSectionAppearance(), func() {
						w.settingsTheme(c, pal)
						w.settingsSidebar(c, pal)
						w.settingsLanguage(c, pal)
					})
					ui.Fieldset(c, locales.SettingsSectionDiff(), func() {
						w.settingsLayout(c, pal)
						settingsSwitch(c, locales.SettingsWordWrap(), &w.settingsWrap, func(on bool) {
							cfg.Update(func(s *Settings) { s.WordWrap = on })
						})
						settingsSwitch(c, locales.SettingsShowWhitespace(), &w.settingsSpace, func(on bool) {
							cfg.Update(func(s *Settings) { s.ShowWhitespace = on })
						})
					})
					ui.Fieldset(c, locales.SettingsSectionCode(), func() {
						ui.Field(c, locales.SettingsUIFont(), func() { w.settingsUIFontInput(c) })
						settingsNumber(c, locales.SettingsUIFontSize(), &w.settingsUISize, 11, 18, 1, func(v float64) {
							cfg.Update(func(s *Settings) { s.UIFontSize = int(math.Round(v)) })
						})
						ui.Field(c, locales.SettingsCodeFont(), func() { w.settingsFontInput(c) })
						settingsNumber(c, locales.SettingsCodeFontSize(), &w.settingsSize, 12, 20, 1, func(v float64) {
							cfg.Update(func(s *Settings) { s.CodeFontSize = int(math.Round(v)) })
						})
						settingsNumber(c, locales.SettingsLineHeight(), &w.settingsLine, 12, 48, 1, func(v float64) {
							cfg.Update(func(s *Settings) { s.CodeLineHeight = float32(math.Round(v)) })
						})
					})
				}).Padding(2, 18, 18)
			})
			ui.Row(c).Padding(12, 18, 14).Gap(8).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(pal.cardBorder).Children(func() {
				if ui.Button(c, locales.SettingsOpenConfig()).Clicked() {
					openConfig()
				}
				ui.Spacer(c)
				if ui.PrimaryButton(c, locales.SettingsDone()).Clicked() {
					w.settingsOpen = false
				}
			})
		})
	})
}

// settingChoice is one of a segmented control's choices.
type settingChoice struct {
	name  string
	value string
}

// settingsSegments puts a segmented control in a field, its segments the
// same width. The choice shows from current, and choosing one takes it.
func settingsSegments(c *ui.Context, pal *palette, label, current string, choices []settingChoice, choose func(string)) {
	t := c.Theme()
	choice := 0
	for i, ch := range choices {
		if ch.value == current {
			choice = i
		}
	}
	ui.Field(c, label, func() {
		seg := ui.SegmentedBase(c, &choice, len(choices))
		seg.Track.Width(settingsControl).Padding(2).Gap(2).Radius(8).Background(colTrack).Label(label).
			Children(func() {
				for i, ch := range choices {
					s := seg.Segment(i).Grow(1).Basis(0).MinWidth(0).Height(26).Radius(6).Center().
						Label(ch.name).TextColor(t.TextMuted).Cursor(ui.CursorPointer)
					if i == choice {
						s.Background(pal.headerBg).Shadow(0, 1, 2, 0, colShadowSoft).TextColor(t.Text)
					}
					s.OnClick(func() { choose(ch.value) })
					s.Children(func() { ui.Text(c, ch.name).FontSize(uiSize(13)).SingleLine() })
				}
			})
	})
}

// settingsNumber puts a number in a field, as AppKit draws one: a field
// the user types in, and the stepper beside it, which steps by one and
// steps again, faster, as it is held. What is typed applies once it is a
// number in range, and shows in full once the field is left.
func settingsNumber(c *ui.Context, label string, value *float64, lo, hi, step float64, set func(float64)) {
	ui.Field(c, label, func() {
		row := ui.Row(c).Gap(4).AlignItems(ui.Center)
		text := ui.Local(row, "text", func() string { return formatNumber(*value) })
		row.Children(func() {
			in := ui.TextInput(c, text).Width(52).TextAlign(ui.End)
			if in.Changed() {
				if v, err := strconv.ParseFloat(strings.TrimSpace(*text), 64); err == nil && v >= lo && v <= hi {
					set(v)
				}
			}
			if !in.Focused() {
				// What the app set, or what was typed, shown in full.
				*text = formatNumber(*value)
			}
			stepper := ui.Stepper(c, value, lo, hi, step).Label(label)
			if stepper.Changed() {
				set(*value)
				*text = formatNumber(*value)
			}
		})
	})
}

// formatNumber writes a number as its field shows it.
func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// settingsSwitch puts a switch in a field: its label names it, and a click
// on the label turns it over. The value is the switch's own, written where
// it says when it changes.
func settingsSwitch(c *ui.Context, label string, value *bool, set func(bool)) {
	ui.Field(c, label, func() {
		if ui.Switch(c, value).Changed() {
			set(*value)
		}
	})
}

// settingsTheme chooses the appearance.
func (w *window) settingsTheme(c *ui.Context, pal *palette) {
	settingsSegments(c, pal, locales.ThemeName(), w.settings.Theme, []settingChoice{
		{locales.SettingsThemeSystem(), "system"}, {locales.ThemeLight(), "light"}, {locales.ThemeDark(), "dark"},
	}, func(theme string) { cfg.Update(func(s *Settings) { s.Theme = theme }) })
}

// settingsUIFontInput chooses the family of the interface.
func (w *window) settingsUIFontInput(c *ui.Context) {
	opts := append([]string{locales.FontSystem()}, w.settingsUIFonts...)
	if ui.Select(c, &w.settingsUIFont, opts).Width(settingsControl).Label(locales.SettingsUIFont()).Changed() {
		family := w.settingsUIFont
		if family == locales.FontSystem() {
			family = ""
		}
		cfg.Update(func(s *Settings) { s.UIFontFamily = family })
	}
}

// settingsFontInput chooses the family of the code.
func (w *window) settingsFontInput(c *ui.Context) {
	opts := append([]string{locales.FontDefault()}, w.settingsFonts...)
	if ui.Select(c, &w.settingsFont, opts).Width(settingsControl).Label(locales.SettingsCodeFont()).Changed() {
		family := w.settingsFont
		if family == locales.FontDefault() {
			family = ""
		}
		cfg.Update(func(s *Settings) { s.CodeFontFamily = family })
	}
}

// settingsLayout chooses split or unified diffs.
func (w *window) settingsLayout(c *ui.Context, pal *palette) {
	settingsSegments(c, pal, locales.SettingsDiffLayout(), w.settings.DiffStyle, []settingChoice{
		{locales.DiffSplit(), "split"}, {locales.DiffUnified(), "unified"},
	}, func(style string) { cfg.Update(func(s *Settings) { s.DiffStyle = style }) })
}

// settingsLanguage chooses the language of the app.
func (w *window) settingsLanguage(c *ui.Context, pal *palette) {
	options := []string{locales.LanguageSystem(), locales.LanguageChinese(), locales.LanguageEnglish()}
	ui.Field(c, locales.SettingsLanguage(), func() {
		if ui.Select(c, &w.settingsLang, options).Width(settingsControl).Label(locales.SettingsLanguage()).Changed() {
			lang := languageValue(w.settingsLang)
			cfg.Update(func(s *Settings) { s.Language = lang })
		}
	})
}

// settingsSidebar chooses the side of the sidebar.
func (w *window) settingsSidebar(c *ui.Context, pal *palette) {
	settingsSegments(c, pal, locales.SettingsSidebar(), w.settings.SidebarPosition, []settingChoice{
		{locales.SidebarLeft(), "left"}, {locales.SidebarRight(), "right"},
	}, func(side string) { cfg.Update(func(s *Settings) { s.SidebarPosition = side }) })
}
