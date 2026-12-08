package app

import (
	"testing"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/git"
)

func TestKindOf(t *testing.T) {
	for path, want := range map[string]string{
		"README.md":                  "docs",
		"docs/guide/setup.ts":        "docs",
		".github/CONTRIBUTING.md":    "docs",
		"src/app.go":                 "code",
		"src/app_test.go":            "tests",
		"web/button.spec.tsx":        "tests",
		"tests/fixtures/a.json":      "tests",
		"vite.config.ts":             "config",
		".eslintrc.json":             "config",
		".github/workflows/ci.yml":   "config",
		"packages/a/tsconfig.json":   "config",
		"Dockerfile":                 "config",
		"go.mod":                     "deps",
		"packages/a/package.json":    "deps",
		"pnpm-lock.yaml":             "generated",
		"dist/app.js":                "generated",
		"api/types.generated.ts":     "generated",
		"packages/web/src/vite.ts":   "code",
		"packages/web/config.ts":     "code",
		"packages/web/src/.eslintrc": "code",
	} {
		f := &diff.File{Path: path, Generated: git.LooksGenerated(path)}
		if got := kinds()[kindOf(f)].key; got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
	if got := kinds()[kindOf(&diff.File{Path: "logo.png", Binary: true})].key; got != "other" {
		t.Errorf("binary: %s", got)
	}
}
