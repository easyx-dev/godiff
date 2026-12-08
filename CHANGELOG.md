# Changelog

All notable changes to Godiff are documented here, following
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Automatic reload: the work tree is watched, and a change reloads the
  review once the writes settle, keeping the file and line in view. The
  toolbar's refresh button and <kbd>⌘R</kbd> refresh by hand.
- Git submodules: a changed submodule is tagged **Submodule** in its
  card's header, its row in the file tree and a commit's list of files, and
  shows its own changed files in the tree, nested under its row, and in the
  review with their diffs, read from the submodule's repository; it commits
  as its gitlink.
- The interface's font and type size are settings of their own
  (`uiFontFamily` and `uiFontSize`), and everything the app draws but the
  code follows them.
- The **Files** tab (<kbd>⌘3</kbd>): the work tree's file tree, ignored files
  included and shown dimmed, the changed files marked as in the review,
  directories read as they open, and a viewer for any file. Markdown is rendered, HTML and SVG
  preview in the system's web view with their own CSS and pictures, pictures
  show as pictures, and every other file opens as its source in a read-only
  code editor with line numbers, wrapping, find and the app's syntax colors.
  Markdown, HTML and SVG read either way, the preview or the source. The
  Files tab of old is the **Changes** tab (<kbd>⌘1</kbd>). The filter
  (<kbd>⌘P</kbd>) searches the files git knows, so an ignored file is
  reached by browsing to it, and shows the first 2000 matches of its count.
  A directory is read in the background as it opens, and the file the
  viewer shows is read again as the work tree changes, keeping its place
  while it does not change.

### Changed

- Find in diffs moved into the toolbar, beside the refresh button, and
  changes no longer wait in a banner to be refreshed.
- The settings window is a form, its settings grouped under Appearance,
  Diffs and Font: the labels line up beside the controls, the controls
  share a width, and the actions sit at its foot. Its numbers are fields
  with a stepper beside them, as AppKit draws them, in place of the
  widgets' own − and + buttons, and the window keeps its actions in view
  however large the type.

- The code is laid out as `cmd/godiff` and `internal/…`: the app and its
  views in `internal/app`, the settings and remembered state in
  `internal/config`, the installed command in `internal/cli`, the editor
  launch in `internal/editor`, with the repository, patch, highlighting,
  file icon and process packages unchanged.

### Removed

- GitHub and GitLab pull request review, and the LLM walkthrough.
- Review comments: adding a comment to a line, copying them as Markdown, and
  the `copyCommentsOnClose` and `reviewCommentsPrefix` settings. J and K still
  move between hunks.

## [0.1.0]

### Added

- A native, minimal, local diff viewer for reviewing Git changes and
  committing them: staged, unstaged and untracked files against `HEAD`,
  split and unified diffs with syntax and word-level highlighting, viewed
  files, History, image previews, a file tree with change counts, file
  icons, find in diffs, a file filter and a command bar.

[Unreleased]: https://github.com/lvyueyang/godiff/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/lvyueyang/godiff/releases/tag/v0.1.0
