package app

import "github.com/easyx-dev/godiff/internal/config"

// Settings are the user's preferences, as internal/config defines them.
type Settings = config.Settings

var (
	// cfg holds the settings, shared by the windows, and keeps them in step
	// with the file.
	cfg = config.Open(config.DefaultPath())
	// state is what the app remembers between runs, apart from the settings.
	state = &config.Store{}
)
