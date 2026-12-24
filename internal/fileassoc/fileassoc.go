// Package fileassoc lists the kinds of files Godiff opens, and, on macOS,
// makes it their default application.
package fileassoc

import (
	_ "embed"
	"encoding/json"
	"errors"
)

// Type is a kind of file the app opens: its extensions, the name it shows
// by, and the MIME type Linux identifies it by, "" for none.
type Type struct {
	Ext      []string `json:"ext"`
	Name     string   `json:"name"`
	MimeType string   `json:"mimeType,omitempty"`
}

// ErrUnsupported is returned on platforms where setting the default
// application is not supported.
var ErrUnsupported = errors.New("godiff: setting the default application is not supported on this platform")

//go:embed types.json
var typesJSON []byte

// Types are the kinds of files the app opens, as mygo.config.ts declares
// them for the system's file manager.
func Types() []Type {
	var types []Type
	if err := json.Unmarshal(typesJSON, &types); err != nil {
		panic("fileassoc: " + err.Error())
	}
	return types
}
