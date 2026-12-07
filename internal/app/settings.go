package app

import (
	"math"
	"sync"

	"github.com/egoist/godiff/locales"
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
	fontsOnce sync.Once
	fontsList []string
)

func monospacedFonts() []string {
	fontsOnce.Do(func() {
		for _, f := range ui.FontFamilies() {
			if f.Monospaced {
				fontsList = append(fontsList, f.Name)
			}
		}
	})
	return fontsList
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

// settingsPage shows the settings page while it is open.
func (w *window) settingsPage(c *ui.Context) {
	if !w.settingsOpen {
		return
	}
	pal := paletteFor(c.Theme())
	ui.DialogBase(c, &w.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(colOverlay)
		panel.Width(540).MaxHeight(660).Radius(16).Background(pal.headerBg).Border(1, pal.cardBorder).
			Shadow(0, 20, 60, 0, colShadow).Clip().Label(locales.SettingsTitle())
		ui.Column(c).Children(func() {
			ui.Row(c).Padding(14, 16, 8).Gap(8).Children(func() {
				ui.Text(c, locales.SettingsTitle()).FontSize(16).Grow(1)
				if ui.Button(c, locales.SettingsDone()).Clicked() {
					w.settingsOpen = false
				}
			})
			ui.Scroll(c).MaxHeight(560).Children(func() {
				ui.Column(c).Padding(2, 16, 12).Gap(13).Children(func() {
					w.settingsTheme(c, pal)
					settingsField(c, locales.SettingsCodeFont(), func() {
						w.settingsFontInput(c)
					})
					settingsField(c, locales.SettingsCodeFontSize(), func() {
						if ui.NumberInput(c, &w.settingsSize, 12, 20, 1).Label(locales.SettingsCodeFontSize()).
							MaxWidth(160).Changed() {
							size := int(math.Round(w.settingsSize))
							cfg.Update(func(s *Settings) { s.CodeFontSize = size })
						}
					})
					settingsField(c, locales.SettingsLineHeight(), func() {
						if ui.NumberInput(c, &w.settingsLine, 12, 48, 1).Label(locales.SettingsLineHeight()).
							MaxWidth(160).Changed() {
							height := float32(math.Round(w.settingsLine))
							cfg.Update(func(s *Settings) { s.CodeLineHeight = height })
						}
					})
					w.settingsLayout(c, pal)
					settingsSwitch(c, locales.SettingsWordWrap(), &w.settingsWrap, func(on bool) {
						cfg.Update(func(s *Settings) { s.WordWrap = on })
					})
					settingsSwitch(c, locales.SettingsShowWhitespace(), &w.settingsSpace, func(on bool) {
						cfg.Update(func(s *Settings) { s.ShowWhitespace = on })
					})
					w.settingsSidebar(c)
					settingsField(c, locales.SettingsLanguage(), func() {
						options := []string{locales.LanguageSystem(), locales.LanguageChinese(), locales.LanguageEnglish()}
						if ui.Select(c, &w.settingsLang, options).
							Label(locales.SettingsLanguage()).MaxWidth(220).Changed() {
							lang := languageValue(w.settingsLang)
							cfg.Update(func(s *Settings) { s.Language = lang })
						}
					})
				})
			})
			ui.Row(c).Padding(10, 16, 14).Gap(8).Justify(ui.End).BorderWidth(1, 0, 0, 0).BorderColor(pal.cardBorder).Children(func() {
				if ui.Button(c, locales.SettingsOpenConfig()).Clicked() {
					openConfig()
				}
			})
		})
	})
}

// settingsField puts a label over a control.
func settingsField(c *ui.Context, label string, control func()) {
	ui.Column(c).Gap(5).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(c.Theme().TextMuted)
		control()
	})
}

// settingChoice is one of a segmented control's choices.
type settingChoice struct {
	name  string
	value string
}

// settingsSegments puts a label over a segmented control. The choice shows
// from current, and choosing one takes it.
func settingsSegments(c *ui.Context, pal *palette, label, current string, choices []settingChoice, choose func(string)) {
	t := c.Theme()
	choice := 0
	for i, ch := range choices {
		if ch.value == current {
			choice = i
		}
	}
	settingsField(c, label, func() {
		seg := ui.SegmentedBase(c, &choice, len(choices))
		seg.Track.Padding(2).Gap(2).Radius(8).Background(colTrack).Label(label).MaxWidth(300).
			Children(func() {
				for i, ch := range choices {
					s := seg.Segment(i).Padding(5, 12).Radius(6).Center().Label(ch.name).TextColor(t.TextMuted).Cursor(ui.CursorPointer)
					if i == choice {
						s.Background(pal.headerBg).TextColor(t.Text)
					}
					s.OnClick(func() { choose(ch.value) })
					s.Children(func() { ui.Text(c, ch.name).FontSize(13) })
				}
			})
	})
}

// settingsSwitch puts a switch, with its label to its left. The value is
// the switch's own, written where it says when it changes.
func settingsSwitch(c *ui.Context, label string, value *bool, set func(bool)) {
	ui.Row(c).MinHeight(26).AlignItems(ui.Center).Label(label + " row").Children(func() {
		ui.Text(c, label).FontSize(14).Grow(1)
		if ui.Switch(c, value).Label(label).Changed() {
			set(*value)
		}
	})
}

// settingsTheme chooses the appearance.
func (w *window) settingsTheme(c *ui.Context, pal *palette) {
	settingsSegments(c, pal, locales.ThemeName(), w.settings.Theme, []settingChoice{
		{locales.ThemeSystem(), "system"}, {locales.ThemeLight(), "light"}, {locales.ThemeDark(), "dark"},
	}, func(theme string) { cfg.Update(func(s *Settings) { s.Theme = theme }) })
}

// settingsFontInput chooses the family of the code.
func (w *window) settingsFontInput(c *ui.Context) {
	opts := append([]string{locales.FontDefault()}, w.settingsFonts...)
	if ui.Select(c, &w.settingsFont, opts).Label(locales.SettingsCodeFont()).Changed() {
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

// settingsSidebar chooses the side of the sidebar.
func (w *window) settingsSidebar(c *ui.Context) {
	settingsSegments(c, paletteFor(c.Theme()), locales.SettingsSidebar(), w.settings.SidebarPosition, []settingChoice{
		{locales.SidebarLeft(), "left"}, {locales.SidebarRight(), "right"},
	}, func(side string) { cfg.Update(func(s *Settings) { s.SidebarPosition = side }) })
}
