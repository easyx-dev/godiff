# Changelog

All notable changes to Godiff are documented here, following
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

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
