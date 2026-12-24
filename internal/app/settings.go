package app

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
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
	w.settingsFontV.Set(w.settingsFont)
	w.settingsSizeV.Set(w.settingsSize)
	w.settingsLineV.Set(w.settingsLine)
	w.settingsLangV.Set(w.settingsLang)
	w.settingsWrapV.Set(w.settingsWrap)
	w.settingsSpaceV.Set(w.settingsSpace)
	w.settingsUIFontV.Set(w.settingsUIFont)
	w.settingsUISizeV.Set(w.settingsUISize)
	w.settingsOpen = true
	w.settingsOpenV.Set(true)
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
	ui.DialogBase(w.settingsOpenV, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(colOverlay))
		panel.Style(s.Width(520), s.MaxHeight(func() float32 { return c.Size().Get().Height - 64 }), s.Radius(16), s.Background(pal.headerBg), s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Shadow(s.BoxShadow{Y: 20, Blur: 60, Color: colShadow}), s.Overflow(s.Clip)).Label(locales.SettingsTitle())
		ui.Column().Children(func() {
			ui.Text(locales.SettingsTitle()).Style(s.FontSize(uiSize(17)), s.Padding(16, 18, 12))
			ui.ScrollView().Style(s.MaxHeight(func() float32 { return max(160, c.Size().Get().Height-180) })).Children(func() {
				ui.Form(func() {
					ui.Fieldset(locales.SettingsSectionAppearance(), func() {
						w.settingsTheme()
						w.settingsSidebar()
						w.settingsLanguage()
					})
					ui.Fieldset(locales.SettingsSectionDiff(), func() {
						w.settingsLayout()
						settingsSwitch(locales.SettingsWordWrap(), w.settingsWrapV, func(on bool) {
							cfg.Update(func(s *Settings) { s.WordWrap = on })
						})
						settingsSwitch(locales.SettingsShowWhitespace(), w.settingsSpaceV, func(on bool) {
							cfg.Update(func(s *Settings) { s.ShowWhitespace = on })
						})
					})
					ui.Fieldset(locales.SettingsSectionCode(), func() {
						ui.Field(locales.SettingsUIFont(), func() { w.settingsUIFontInput() })
						settingsNumber(locales.SettingsUIFontSize(), w.settingsUISizeV, 11, 18, 1, func(v float64) {
							cfg.Update(func(s *Settings) { s.UIFontSize = int(math.Round(v)) })
						})
						ui.Field(locales.SettingsCodeFont(), func() { w.settingsFontInput() })
						settingsNumber(locales.SettingsCodeFontSize(), w.settingsSizeV, 12, 20, 1, func(v float64) {
							cfg.Update(func(s *Settings) { s.CodeFontSize = int(math.Round(v)) })
						})
						settingsNumber(locales.SettingsLineHeight(), w.settingsLineV, 12, 48, 1, func(v float64) {
							cfg.Update(func(s *Settings) { s.CodeLineHeight = float32(math.Round(v)) })
						})
					})
				}).Style(s.Padding(2, 18, 18))
			})
			ui.Row().Style(s.Padding(12, 18, 14), s.Gap(8), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(pal.cardBorder)).Children(func() {
				ui.Button(locales.SettingsOpenConfig()).OnClick(openConfig)
				ui.Spacer()
				ui.PrimaryButton(locales.SettingsDone()).OnClick(func() {
					w.settingsOpen = false
					w.settingsOpenV.Set(false)
				})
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
func settingsSegments(label, current string, choices []settingChoice, choose func(string)) {
	initial := 0
	for i, ch := range choices {
		if ch.value == current {
			initial = i
		}
	}
	choice := ui.NewSignal(initial)
	ui.Field(label, func() {
		seg := ui.SegmentedBase(choice)
		seg.Group.Style(s.Width(settingsControl), s.Padding(2), s.Gap(2), s.Radius(8), s.Background(colTrack)).Label(label).Children(func() {
			for i, ch := range choices {
				seg.Segment().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(26), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Checked(s.Background(s.Palette.Surface), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadowSoft}), s.TextColor(s.Palette.Text)), s.Hover(s.Background(colChip))).Label(ch.name).Children(func() {
					ui.Text(ch.name).Style(s.FontSize(uiSize(13)), s.SingleLine(true))
				})
				_ = i
			}
		})
		ui.Watch(choice.Get, func(v, prev int) {
			if v == prev || v < 0 || v >= len(choices) {
				return
			}
			choose(choices[v].value)
		})
	})
}

// settingsNumber puts a number in a field, as AppKit draws one: a field
// the user types in, and the stepper beside it, which steps by one and
// steps again, faster, as it is held. What is typed applies once it is a
// number in range, and shows in full once the field is left.
func settingsNumber(label string, value *ui.Signal[float64], lo, hi, step float64, set func(float64)) {
	ui.Field(label, func() {
		row := ui.Row().Style(s.Gap(4), s.Align(s.Center))
		row.Children(func() {
			text := ui.NewSignal(formatNumber(value.Peek()))
			in := ui.TextInput(text).Style(s.Width(52), s.TextAlign(s.End))
			in.OnChange(func() {
				if v, err := strconv.ParseFloat(strings.TrimSpace(text.Peek()), 64); err == nil && v >= lo && v <= hi {
					set(v)
				}
			})
			in.OnFocusLeave(func() {
				// What the app set, or what was typed, shown in full.
				text.Set(formatNumber(value.Peek()))
			})
			stepper := ui.Stepper(value, lo, hi, step).Label(label)
			stepper.OnChange(func() {
				v := value.Peek()
				set(v)
				text.Set(formatNumber(v))
			})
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
func settingsSwitch(label string, value *ui.Signal[bool], set func(bool)) {
	ui.Field(label, func() {
		sw := ui.Switch(value, label)
		sw.OnChange(func() { set(value.Peek()) })
	})
}

// settingsTheme chooses the appearance.
func (w *window) settingsTheme() {
	settingsSegments(locales.ThemeName(), w.settings.Theme, []settingChoice{
		{locales.SettingsThemeSystem(), "system"}, {locales.ThemeLight(), "light"}, {locales.ThemeDark(), "dark"},
	}, func(theme string) { cfg.Update(func(s *Settings) { s.Theme = theme }) })
}

// settingsUIFontInput chooses the family of the interface.
func (w *window) settingsUIFontInput() {
	opts := append([]string{locales.FontSystem()}, w.settingsUIFonts...)
	sel := ui.Select(w.settingsUIFontV, opts).Style(s.Width(settingsControl)).Label(locales.SettingsUIFont())
	sel.OnChange(func() {
		family := w.settingsUIFontV.Peek()
		if family == locales.FontSystem() {
			family = ""
		}
		cfg.Update(func(s *Settings) { s.UIFontFamily = family })
	})
}

// settingsFontInput chooses the family of the code.
func (w *window) settingsFontInput() {
	opts := append([]string{locales.FontDefault()}, w.settingsFonts...)
	sel := ui.Select(w.settingsFontV, opts).Style(s.Width(settingsControl)).Label(locales.SettingsCodeFont())
	sel.OnChange(func() {
		family := w.settingsFontV.Peek()
		if family == locales.FontDefault() {
			family = ""
		}
		cfg.Update(func(s *Settings) { s.CodeFontFamily = family })
	})
}

// settingsLayout chooses split or unified diffs.
func (w *window) settingsLayout() {
	settingsSegments(locales.SettingsDiffLayout(), w.settings.DiffStyle, []settingChoice{
		{locales.DiffSplit(), "split"}, {locales.DiffUnified(), "unified"},
	}, func(style string) { cfg.Update(func(s *Settings) { s.DiffStyle = style }) })
}

// settingsLanguage chooses the language of the app.
func (w *window) settingsLanguage() {
	options := []string{locales.LanguageSystem(), locales.LanguageChinese(), locales.LanguageEnglish()}
	ui.Field(locales.SettingsLanguage(), func() {
		sel := ui.Select(w.settingsLangV, options).Style(s.Width(settingsControl)).Label(locales.SettingsLanguage())
		sel.OnChange(func() {
			lang := languageValue(w.settingsLangV.Peek())
			cfg.Update(func(s *Settings) { s.Language = lang })
		})
	})
}

// settingsSidebar chooses the side of the sidebar.
func (w *window) settingsSidebar() {
	settingsSegments(locales.SettingsSidebar(), w.settings.SidebarPosition, []settingChoice{
		{locales.SidebarLeft(), "left"}, {locales.SidebarRight(), "right"},
	}, func(side string) { cfg.Update(func(s *Settings) { s.SidebarPosition = side }) })
}
