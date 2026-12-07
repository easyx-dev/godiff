// Package config holds Godiff's settings, in ~/.godiff/godiff.jsonc as
// codiff keeps its own in ~/.codiff/codiff.jsonc, and the state it
// remembers between runs.
package config

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Settings are the user's preferences.
type Settings struct {
	CodeFontFamily  string  `json:"codeFontFamily"`
	CodeFontSize    int     `json:"codeFontSize"`
	CodeLineHeight  float32 `json:"codeLineHeight"` // 0 is derived from the font size
	DiffStyle       string  `json:"diffStyle"`      // split or unified
	EditorCommand   string  `json:"editorCommand"`
	Language        string  `json:"language"`        // auto, zh or en
	SidebarPosition string  `json:"sidebarPosition"` // left or right
	ShowWhitespace  bool    `json:"showWhitespace"`
	Theme           string  `json:"theme"` // system, light or dark
	WordWrap        bool    `json:"wordWrap"`
	// UIFontFamily and UIFontSize are the font and the size of the
	// interface, "" and 0 for the system's own.
	UIFontFamily string `json:"uiFontFamily"`
	UIFontSize   int    `json:"uiFontSize"`
}

// DefaultSettings are the settings without a file.
func DefaultSettings() Settings {
	return Settings{
		CodeFontSize:    14,
		DiffStyle:       "split",
		Language:        "zh",
		SidebarPosition: "left",
		Theme:           "system",
	}
}

// normalize keeps the settings within what they may be.
func (s *Settings) normalize() {
	d := DefaultSettings()
	s.CodeFontFamily = strings.TrimSpace(s.CodeFontFamily)
	if s.CodeFontSize == 0 {
		s.CodeFontSize = d.CodeFontSize
	}
	s.CodeFontSize = min(max(s.CodeFontSize, 12), 20)
	if s.CodeLineHeight != 0 {
		s.CodeLineHeight = min(max(s.CodeLineHeight, 12), 48)
	}
	if s.DiffStyle != "split" && s.DiffStyle != "unified" {
		s.DiffStyle = d.DiffStyle
	}
	if s.Language != "auto" && s.Language != "zh" && s.Language != "en" {
		s.Language = d.Language
	}
	if s.SidebarPosition != "left" && s.SidebarPosition != "right" {
		s.SidebarPosition = d.SidebarPosition
	}
	if s.Theme != "system" && s.Theme != "light" && s.Theme != "dark" {
		s.Theme = d.Theme
	}
	s.UIFontFamily = strings.TrimSpace(s.UIFontFamily)
	if s.UIFontSize != 0 {
		s.UIFontSize = min(max(s.UIFontSize, 11), 18)
	}
}

// DefaultPath is where the settings live.
func DefaultPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".godiff", "godiff.jsonc")
}

// Config holds the settings, shared by the windows, and keeps them in
// step with the file.
type Config struct {
	mu       sync.Mutex
	path     string
	settings Settings
	modTime  time.Time
	onChange map[int]func(Settings)
	nextID   int
}

// Open reads the settings of the file at path, which may not exist.
func Open(path string) *Config {
	c := &Config{path: path, settings: DefaultSettings()}
	c.load()
	return c
}

// Get returns the current settings.
func (c *Config) Get() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settings
}

// Update changes the settings and writes them.
func (c *Config) Update(fn func(s *Settings)) {
	c.mu.Lock()
	fn(&c.settings)
	c.settings.normalize()
	s := c.settings
	c.mu.Unlock()
	c.write(s)
	c.notify(s)
}

// OnChange calls fn whenever the settings change, from any goroutine, and
// returns a function that stops it.
func (c *Config) OnChange(fn func(Settings)) (off func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.onChange == nil {
		c.onChange = map[int]func(Settings){}
	}
	c.nextID++
	id := c.nextID
	c.onChange[id] = fn
	return func() {
		c.mu.Lock()
		delete(c.onChange, id)
		c.mu.Unlock()
	}
}

func (c *Config) notify(s Settings) {
	c.mu.Lock()
	fns := make([]func(Settings), 0, len(c.onChange))
	for _, fn := range c.onChange {
		fns = append(fns, fn)
	}
	c.mu.Unlock()
	for _, fn := range fns {
		fn(s)
	}
}

func (c *Config) load() bool {
	fi, err := os.Stat(c.path)
	if err != nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if fi.ModTime().Equal(c.modTime) {
		return false
	}
	c.modTime = fi.ModTime()
	data, err := os.ReadFile(c.path)
	if err != nil {
		return false
	}
	var file struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(stripJSONC(data), &file); err != nil {
		log.Printf("godiff: %s: %v", c.path, err)
		return false
	}
	s := DefaultSettings()
	if len(file.Settings) > 0 {
		// Fields of the wrong type keep their defaults.
		var fields map[string]json.RawMessage
		json.Unmarshal(file.Settings, &fields)
		for k, v := range fields {
			one, _ := json.Marshal(map[string]json.RawMessage{k: v})
			json.Unmarshal(one, &s)
		}
	}
	s.normalize()
	c.settings = s
	return true
}

func (c *Config) write(s Settings) {
	data, err := json.MarshalIndent(map[string]any{"settings": s}, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return
	}
	if err := os.WriteFile(c.path, append(data, '\n'), 0o644); err != nil {
		log.Printf("godiff: %v", err)
		return
	}
	if fi, err := os.Stat(c.path); err == nil {
		c.mu.Lock()
		c.modTime = fi.ModTime()
		c.mu.Unlock()
	}
}

// Ensure writes the file with the defaults when there is none, for the
// user to edit, and returns its path.
func (c *Config) Ensure() string {
	if _, err := os.Stat(c.path); err != nil {
		c.write(c.Get())
	}
	return c.path
}

// Watch reads the file again when it changes.
func (c *Config) Watch() {
	go func() {
		for range time.Tick(time.Second) {
			if c.load() {
				c.notify(c.Get())
			}
		}
	}()
}
