// Package cli installs the godiff command and reads the options the
// launcher passes to it.
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

// TakeCwd takes the --cwd option out of a command line: the directory the
// godiff command ran in, which `open` does not pass on.
func TakeCwd(args []string, wd string) ([]string, string) {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--cwd" && i+1 < len(args) {
			wd = args[i+1]
			i++
			continue
		}
		if v, ok := strings.CutPrefix(args[i], "--cwd="); ok {
			wd = v
			continue
		}
		out = append(out, args[i])
	}
	return out, wd
}

// appBundle returns the .app holding the running executable, "" outside
// one.
func appBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	for dir := filepath.Dir(exe); dir != "/" && dir != "."; dir = filepath.Dir(dir) {
		if strings.HasSuffix(dir, ".app") {
			return dir
		}
	}
	return ""
}

// command is the name of the installed command: godiff-dev in
// development, so that it does not take the place of the installed app's.
func command(dev bool) string {
	if dev {
		return "godiff-dev"
	}
	return "godiff"
}

// script is the command's script: it opens the app on the repository it
// runs in. bundle is the .app holding the app, "" outside one, and exe is
// the executable that stands in for it then.
func script(bundle, exe string) string {
	if bundle != "" && runtime.GOOS == "darwin" {
		return fmt.Sprintf("#!/bin/sh\n# Reviews the changes of the Git repository here with Godiff.\nexec open -n -a %q --args --cwd \"$PWD\" \"$@\"\n", bundle)
	}
	return fmt.Sprintf("#!/bin/sh\n# Reviews the changes of the Git repository here with Godiff.\n%q --cwd \"$PWD\" \"$@\" >/dev/null 2>&1 &\n", exe)
}

// Install writes the command into a directory of the PATH.
func Install() {
	go func() {
		home, _ := os.UserHomeDir()
		name := command(mygo.IsDev())
		exe, _ := os.Executable()
		content := script(appBundle(), exe)
		dirs := []string{"/usr/local/bin", "/opt/homebrew/bin", filepath.Join(home, ".local", "bin")}
		var errs []string
		for _, dir := range dirs {
			if _, err := os.Stat(dir); err != nil && dir != dirs[len(dirs)-1] {
				continue
			}
			os.MkdirAll(dir, 0o755)
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
				errs = append(errs, err.Error())
				continue
			}
			os.Chmod(path, 0o755)
			mygo.Dialog.Message(mygo.MessageOptions{
				Type:    mygo.MessageInfo,
				Message: "The " + name + " command is installed",
				Detail:  "It is at " + path + ". Run " + name + " in a Git repository to review its changes, or " + name + " <commit> and " + name + " <branch>.",
			})
			return
		}
		mygo.Dialog.Error("Could not install the "+name+" command", strings.Join(errs, "\n"))
	}()
}
