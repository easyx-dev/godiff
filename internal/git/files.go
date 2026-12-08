package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Files lists the files git knows, for the app's file filter: the ones it
// tracks, and the untracked ones that are not ignored, in the order a file
// tree shows them. The Files tree itself reads the work tree's directories,
// so ignored files show there; a submodule's gitlink is left out of this
// list, its files belonging to the submodule's own repository.
func (r *Repo) Files() ([]string, error) {
	// The mode of a cached entry tells a gitlink (160000) from a file.
	tracked, err := r.Git("ls-files", "-s", "-z", "--cached", "--", ".")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var paths []string
	for _, rec := range bytes.Split(tracked, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, path, ok := strings.Cut(string(rec), "\t")
		if !ok || path == "" || strings.HasPrefix(meta, "160000 ") {
			continue
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	out, err := r.Git("ls-files", "-z", "--others", "--exclude-standard", "--", ".")
	if err != nil {
		return nil, err
	}
	for _, p := range bytes.Split(out, []byte{0}) {
		path := string(p)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	slices.SortFunc(paths, ComparePaths)
	return paths, nil
}

// Ignored returns which of the paths git's ignore rules match, by the
// .gitignore files, the excludes of .git/info/exclude and the user's
// global ones, so that a file tree can show them dimmed. A rule that
// matches a directory matches everything under it; a path the index holds
// is never ignored, whatever the rules say.
func (r *Repo) Ignored(paths []string) map[string]bool {
	ignored := map[string]bool{}
	if len(paths) == 0 {
		return ignored
	}
	var stdin bytes.Buffer
	for _, p := range paths {
		stdin.WriteString(p)
		stdin.WriteByte(0)
	}
	// check-ignore exits 1 when none of the paths is ignored, which is not
	// a failure: what it printed is what it matched.
	out, _ := run(context.Background(), r.Root, &stdin, "check-ignore", "-z", "--stdin")
	for _, p := range bytes.Split(out, []byte{0}) {
		if len(p) > 0 {
			ignored[string(p)] = true
		}
	}
	return ignored
}

// AbsPath returns the absolute path of a file of the work tree, path being
// relative to the repository's root. A path that is empty, absolute, or
// reaches outside the repository is an error: the app reads the
// repository's own files, and nothing else.
func (r *Repo) AbsPath(path string) (string, error) {
	slash := filepath.ToSlash(path)
	if slash == "" || strings.HasPrefix(slash, "/") || filepath.IsAbs(slash) {
		return "", fmt.Errorf("godiff: %q is not a file of the repository", path)
	}
	clean := filepath.Clean(filepath.FromSlash(slash))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("godiff: %q is outside the repository", path)
	}
	abs := filepath.Join(r.Root, clean)
	rel, err := filepath.Rel(r.Root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("godiff: %q is outside the repository", path)
	}
	return abs, nil
}

// ReadFile reads a file of the work tree, at most limit bytes: tooLarge is
// true, and the data nil, when the file is larger, so that a huge file is
// not read to be refused.
func (r *Repo) ReadFile(path string, limit int64) (data []byte, tooLarge bool, err error) {
	abs, err := r.AbsPath(path)
	if err != nil {
		return nil, false, err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, false, err
	}
	if fi.IsDir() {
		return nil, false, fmt.Errorf("godiff: %s is a directory", path)
	}
	if limit > 0 && fi.Size() > limit {
		return nil, true, nil
	}
	data, err = os.ReadFile(abs)
	if err != nil {
		return nil, false, err
	}
	return data, false, nil
}
