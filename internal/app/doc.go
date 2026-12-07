// Package app is Godiff: a native, minimal, local diff viewer for reviewing
// Git changes and committing them, after codiff, drawn by MyGo.
//
//	godiff                 the uncommitted changes of the repository here
//	godiff <path>          those of another repository
//	godiff <commit>        a commit, as HEAD~1 or a1b2c3d
//	godiff <branch>        the work tree's changes since it branched off
//
// Main runs the app; the window and its views live here, the repository in
// internal/git, the patches in internal/diff, and the highlighting in
// internal/highlight.
//
//go:generate go run github.com/egoist/godiff/tools/genicon
//go:generate go run github.com/egoist/godiff/tools/genassets
package app
