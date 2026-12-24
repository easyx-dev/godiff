package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/easyx-dev/godiff/internal/git"
)

const usage = `Usage: godiff [<commit> | <branch>] [<path>]

Review the uncommitted changes of the Git repository at <path> (default:
the current directory), a commit, or the work tree's changes since it
branched off <branch>. A path to a file opens its repository with the
file shown in the Files tab.

Options:
  --commit <ref>   review a commit
  --branch <ref>   compare the work tree with a branch
  --cwd <dir>      the directory relative paths start from
  -h, --help       show this help
`

// request is what a command line asks to open: a repository, its source,
// and the file of it to show, "" for none.
type request struct {
	dir  string
	src  source
	file string
}

var commitLike = regexp.MustCompile(`^([0-9a-fA-F]{4,64}|(HEAD|@)([~^][0-9]*)*|.*[~^].*|.*@\{.*\})$`)

// parseArgs reads a command line, relative to dir.
func parseArgs(args []string, dir string) (request, error) {
	req := request{dir: dir}
	var refs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			return req, errHelp
		case a == "--commit" || a == "--branch":
			if i+1 >= len(args) {
				return req, fmt.Errorf("%s needs a revision", a)
			}
			i++
			kind := sourceCommit
			if a == "--branch" {
				kind = sourceBranch
			}
			req.src = source{kind: kind, ref: args[i]}
		case strings.HasPrefix(a, "-psn_"), a == "":
			// What macOS passes to apps opened from Finder.
		case strings.HasPrefix(a, "-"):
			return req, fmt.Errorf("unknown option %s", a)
		case strings.HasPrefix(a, "/") || strings.HasPrefix(a, "./") || strings.HasPrefix(a, "../") || strings.HasPrefix(a, "~"):
			setPath(&req, resolve(dir, a))
		default:
			refs = append(refs, a)
		}
	}
	for _, a := range refs {
		if fi, err := os.Stat(resolve(dir, a)); err == nil && fi.IsDir() && !commitLike.MatchString(a) {
			req.dir = resolve(dir, a)
			continue
		}
		if fi, err := os.Stat(resolve(dir, a)); err == nil && !fi.IsDir() && !commitLike.MatchString(a) {
			setPath(&req, resolve(dir, a))
			continue
		}
		if req.src.kind != sourceWorkingTree {
			return req, fmt.Errorf("unexpected argument %s", a)
		}
		req.src = source{kind: sourceBranch, ref: a}
	}
	// A revision is a commit unless it names a branch.
	if req.src.kind == sourceBranch && req.src.ref != "" {
		if repo, err := git.Open(req.dir); err == nil {
			_, local := repo.Git("show-ref", "--verify", "--quiet", "refs/heads/"+req.src.ref)
			_, remote := repo.Git("show-ref", "--verify", "--quiet", "refs/remotes/"+req.src.ref)
			if local != nil && remote != nil {
				if _, err := repo.Resolve(req.src.ref); err == nil {
					req.src.kind = sourceCommit
				} else {
					return req, fmt.Errorf("%q is neither a branch nor a commit of this repository", req.src.ref)
				}
			}
		}
	}
	return req, nil
}

var errHelp = fmt.Errorf("help")

// setPath records a path the command line names: the file to show when it
// is one, and the directory holding it, the repository's own otherwise.
func setPath(req *request, p string) {
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
		req.file = p
		req.dir = filepath.Dir(p)
		return
	}
	req.dir = p
	req.file = ""
}

func resolve(dir, p string) string {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[2:])
		}
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(dir, p)
}
