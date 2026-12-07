// Package project finds a project's root, for the tools that read and
// write its files wherever they are run from.
package project

import (
	"fmt"
	"os"
	"path/filepath"
)

// Root returns dir, or the nearest directory above the working directory
// holding a go.mod.
func Root(dir string) (string, error) {
	start := dir
	if start == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		start = wd
	}
	for d := start; ; {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("godiff: no go.mod above %s", start)
		}
		d = parent
	}
}
