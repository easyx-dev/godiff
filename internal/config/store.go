package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Store keeps what the app remembers apart from the settings: the files
// viewed in each repository, and the layout of the window.
type Store struct {
	mu      sync.Mutex
	writeMu sync.Mutex // serializes what writes the file
	path    string
	data    storeData
	// saveTimer is the pending write of the workspace, which coalesces the
	// changes that clicking through the tabs makes.
	saveTimer *time.Timer
}

type storeData struct {
	// Viewed maps repository roots to the fingerprints of the files
	// viewed, by path.
	Viewed       map[string]map[string]string `json:"viewed"`
	SidebarWidth float32                      `json:"sidebarWidth"`
	SidebarShown *bool                        `json:"sidebarShown"`
	// Recent are the repositories opened, the last first: File → Open
	// Recent lists them, and the app opens the first when started without
	// one, from the Dock.
	Recent []string `json:"recent"`
	// Tabs are the repositories of each window, by window, and TabCurrent
	// the one shown in each: the app reopens them as it starts.
	Tabs         [][]string `json:"tabs,omitempty"`
	TabCurrent   []int      `json:"tabCurrent,omitempty"`
	ActiveWindow int        `json:"activeWindow,omitempty"`
	// LastRepository is the repository opened last, as kept before Recent.
	LastRepository string `json:"lastRepository,omitempty"`
	// FileHandlers maps an extension to the application the system opened
	// its files with before Godiff took the place, so that unassociating
	// hands them back.
	FileHandlers map[string]FileHandler `json:"fileHandlers,omitempty"`
}

// maxRecent is how many repositories File → Open Recent lists.
const maxRecent = 10

// Open reads the state of the app from its user data directory.
func (s *Store) Open() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return
	}
	s.path = filepath.Join(dir, "state.json")
	if data, err := os.ReadFile(s.path); err == nil {
		json.Unmarshal(data, &s.data)
	}
	if s.data.Viewed == nil {
		s.data.Viewed = map[string]map[string]string{}
	}
	if len(s.data.Recent) == 0 && s.data.LastRepository != "" {
		s.data.Recent = []string{s.data.LastRepository}
	}
	s.data.LastRepository = ""
}

// Viewed returns the fingerprints of the files viewed in a repository, by
// path.
func (s *Store) Viewed(root string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for k, v := range s.data.Viewed[root] {
		out[k] = v
	}
	return out
}

// SetViewed remembers a file as viewed, or forgets it when the
// fingerprint is empty.
func (s *Store) SetViewed(root, path, fingerprint string) {
	s.mu.Lock()
	if s.data.Viewed == nil {
		s.data.Viewed = map[string]map[string]string{}
	}
	m := s.data.Viewed[root]
	if m == nil {
		m = map[string]string{}
		s.data.Viewed[root] = m
	}
	if fingerprint == "" {
		delete(m, path)
	} else {
		m[path] = fingerprint
	}
	s.mu.Unlock()
	s.Save()
}

// Layout returns the width of the sidebar and whether it is shown.
func (s *Store) Layout() (width float32, shown bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	width, shown = s.data.SidebarWidth, true
	if width == 0 {
		width = 280
	}
	if s.data.SidebarShown != nil {
		shown = *s.data.SidebarShown
	}
	return
}

// SetLayout remembers the layout of the sidebar.
func (s *Store) SetLayout(width float32, shown bool) {
	s.mu.Lock()
	s.data.SidebarWidth, s.data.SidebarShown = width, &shown
	s.mu.Unlock()
	s.Save()
}

// Recent returns the repositories opened, the last first.
func (s *Store) Recent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.data.Recent)
}

// AddRecent puts a repository first among the recent ones, and reports
// whether that changed them.
func (s *Store) AddRecent(root string) bool {
	s.mu.Lock()
	if len(s.data.Recent) > 0 && s.data.Recent[0] == root {
		s.mu.Unlock()
		return false
	}
	recent := slices.DeleteFunc(slices.Clone(s.data.Recent), func(r string) bool { return r == root })
	recent = slices.Insert(recent, 0, root)
	s.data.Recent = recent[:min(len(recent), maxRecent)]
	s.mu.Unlock()
	s.Save()
	return true
}

// ClearRecent forgets the repositories opened.
func (s *Store) ClearRecent() {
	s.mu.Lock()
	s.data.Recent = nil
	s.mu.Unlock()
	s.Save()
}

// Workspace returns the repositories of each window, the one shown in each,
// and the window with the focus.
func (s *Store) Workspace() (tabs [][]string, currents []int, active int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tabs = make([][]string, len(s.data.Tabs))
	for i, roots := range s.data.Tabs {
		tabs[i] = slices.Clone(roots)
	}
	return tabs, slices.Clone(s.data.TabCurrent), s.data.ActiveWindow
}

// SetWorkspace remembers the repositories of each window, the one shown in
// each, and the window with the focus. It writes the file once the changes
// settle, as clicking through the tabs changes it often.
func (s *Store) SetWorkspace(tabs [][]string, currents []int, active int) {
	s.mu.Lock()
	s.data.Tabs = make([][]string, len(tabs))
	for i := range tabs {
		s.data.Tabs[i] = slices.Clone(tabs[i])
	}
	s.data.TabCurrent = slices.Clone(currents)
	s.data.ActiveWindow = active
	s.mu.Unlock()
	s.saveSoon()
}

// workspaceDelay is how long the changes of the workspace settle before
// the file is written.
const workspaceDelay = 250 * time.Millisecond

// saveSoon writes the state once the changes settle, coalescing quick ones.
func (s *Store) saveSoon() {
	if s.path == "" {
		return
	}
	s.mu.Lock()
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	s.saveTimer = time.AfterFunc(workspaceDelay, func() {
		s.mu.Lock()
		s.saveTimer = nil
		s.mu.Unlock()
		s.Save()
	})
	s.mu.Unlock()
}

// Flush writes the state now, as the app quits.
func (s *Store) Flush() {
	s.mu.Lock()
	if s.saveTimer != nil {
		s.saveTimer.Stop()
		s.saveTimer = nil
	}
	s.mu.Unlock()
	s.Save()
}

// FileHandler is an application the system opens a kind of file with: its
// bundle identifier, and the name it shows by.
type FileHandler struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// FileHandler returns the application that opened the files of ext before
// Godiff did, the zero value for none.
func (s *Store) FileHandler(ext string) FileHandler {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.FileHandlers[ext]
}

// SetFileHandler remembers the application that opened the files of ext
// before Godiff did, and forgets it for the zero value.
func (s *Store) SetFileHandler(ext string, h FileHandler) {
	s.mu.Lock()
	if h.ID == "" {
		delete(s.data.FileHandlers, ext)
	} else {
		if s.data.FileHandlers == nil {
			s.data.FileHandlers = map[string]FileHandler{}
		}
		s.data.FileHandlers[ext] = h
	}
	s.mu.Unlock()
	s.Save()
}

// Save writes the state to its file.
func (s *Store) Save() {
	if s.path == "" {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	data, err := json.Marshal(s.data)
	s.mu.Unlock()
	if err == nil {
		os.WriteFile(s.path, data, 0o644)
	}
}
