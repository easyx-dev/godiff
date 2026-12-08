package cli

import (
	"runtime"
	"strings"
	"testing"
)

func TestCommandKeepsDevelopmentApart(t *testing.T) {
	if got := command(false); got != "godiff" {
		t.Errorf("command(false) = %q, want %q", got, "godiff")
	}
	if got := command(true); got != "godiff-dev" {
		t.Errorf("command(true) = %q, want %q", got, "godiff-dev")
	}
}

func TestScriptOpensTheApp(t *testing.T) {
	const (
		bundle = "/Applications/Godiff Dev.app"
		exe    = "/Applications/Godiff Dev.app/Contents/MacOS/Godiff"
	)
	got := script(bundle, exe)
	if runtime.GOOS == "darwin" {
		for _, want := range []string{"open -n -a", bundle, "--cwd"} {
			if !strings.Contains(got, want) {
				t.Errorf("script(%q, %q) = %q, want it to contain %q", bundle, exe, got, want)
			}
		}
		return
	}
	for _, want := range []string{exe, "--cwd"} {
		if !strings.Contains(got, want) {
			t.Errorf("script(%q, %q) = %q, want it to contain %q", bundle, exe, got, want)
		}
	}
}

func TestScriptRunsTheExecutableOutsideABundle(t *testing.T) {
	const exe = "/var/folders/go-build123/b001/exe/godiff"
	got := script("", exe)
	for _, want := range []string{exe, "--cwd"} {
		if !strings.Contains(got, want) {
			t.Errorf("script(%q, %q) = %q, want it to contain %q", "", exe, got, want)
		}
	}
}
