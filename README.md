# Godiff

A native, minimal, local diff viewer for reviewing Git changes and committing
them: a reimplementation of [codiff](https://github.com/nkzw-tech/codiff) in Go
with [MyGo](https://mygo.egoist.dev/)'s native UI. No JavaScript: the window is
drawn by MyGo on the GPU, with the system's fonts, accent color, dark mode,
menus and vibrancy. HTML and SVG previews use the system's web view, as a
browser renders them.

<img width="1222" height="844" alt="截屏 2026-10-05 at 00 12 00 (2)" src="https://github.com/user-attachments/assets/a665076b-af70-4c70-b487-fe93b70cfa71" />


## Features

- **Review local changes**: staged, unstaged and untracked files against
  `HEAD`, in one scrolling surface of file cards with sticky headers.
- **Split and unified diffs** with syntax highlighting (codiff's Licht and
  Dunkel palettes), word-level change highlighting, and unchanged lines that
  expand 100 at a time or all at once. New and deleted files show in one
  column.
- **Viewed files**: marking a file viewed collapses it, and it opens again
  once it changes. Generated files (lockfiles, `*.min.js`,
  `linguist-generated`, …) and dependency folders start collapsed.
- **Commit** the files you choose, with a subject and a summary, from the
  sidebar's Commit button. Other staged work stays staged.
- **History**: browse commits and review any of them, or compare the work
  tree with a branch.
- **Browse the whole repository** (<kbd>⌘3</kbd>): a file tree of the work
  tree, ignored files included and shown dimmed, changed files marked as in
  the review, and a viewer for any file. Markdown is rendered in the app's
  colors, HTML and SVG in the system's web view with their own CSS and
  pictures, pictures as pictures, and every other file as its source in a
  read-only code editor with line numbers, wrapping and find. Markdown,
  HTML and SVG read either way, the preview or the source, and the viewer
  follows the code font, size, line height, wrapping and whitespace of the
  settings. A directory is read as it opens, so a large one costs nothing
  until then.
- **Find in diffs** (<kbd>⌘F</kbd>), its field in the toolbar beside the
  refresh button, a **file filter** (<kbd>⌘P</kbd>) and a **command bar**
  (<kbd>⌘K</kbd>).
- **Submodules**: a submodule whose commit or own work tree changed shows
  its row in the file tree, tagged **Submodule**, with the changed files
  inside it nested under it, read from the submodule's repository, and
  commits as its gitlink.
- Image previews of changed pictures, a file tree with change counts and
  status letters, and an automatic reload: the work tree is watched, and
  a change reloads the review once it settles, leaving the file and line
  being read in view.
- Sidebar navigation selects files, directories and commits on pointer
  press, showing the new selection as the sidebar takes focus.
  Directory disclosure and button actions activate on release.
- **File icons** of each kind of file, in its color, as codiff's file tree
  draws them: the icons of [@pierre/trees](https://www.npmjs.com/package/@pierre/trees).
- **Settings** (<kbd>⌘,</kbd>): the theme (system, light or dark), the
  interface's font and type size, the code font, its size and line height,
  the diff layout, word wrap, whitespace and the language, applied as they
  change and kept in `godiff.jsonc`.
- **Select code**: drag across the diff to select the lines, and
  <kbd>⌘C</kbd> to copy the code. Line numbers are left out.
- **Chinese and English**: the whole app — its views, command bar, dialogs,
  menus and shortcuts — in either language, Chinese by default.

## Usage

```sh
go run ./cmd/godiff [<commit> | <branch>] [<path>]
```

- `godiff` reviews the uncommitted changes of the repository you are in.
- `godiff HEAD~1` reviews a commit, against its first parent.
- `godiff main` compares the work tree, committed or not, with where it
  branched off `main`.
- `godiff ../other-repo` opens another repository.

Every repository opens in a window of its own. **Godiff → Install Command Line
Tool…** installs a `godiff` command that opens the app on the repository it
runs in. Started from Finder or the Dock, the app reopens the repository opened
last, and **File → Open Recent** lists the ten opened lately.

### Keyboard

| Keys | |
|---|---|
| <kbd>⌘K</kbd> | Command bar |
| <kbd>⌘P</kbd> | Filter files |
| <kbd>⌘F</kbd> | Find in diffs |
| <kbd>J</kbd> / <kbd>K</kbd> | Next / previous hunk |
| <kbd>⌘↩</kbd> | Commit, in the commit view |
| <kbd>⌘⇧B</kbd> | Toggle the sidebar |
| <kbd>⌘1</kbd> / <kbd>⌘2</kbd> / <kbd>⌘3</kbd> | Changes / History / Files |
| <kbd>⌥Z</kbd> | Toggle word wrap |
| <kbd>⌘⇧O</kbd> | Open the file in your editor |
| <kbd>⌘R</kbd> | Refresh the changes |
| <kbd>⌘+</kbd> / <kbd>⌘-</kbd> / <kbd>⌘0</kbd> | Code font size |
| <kbd>⌘,</kbd> | Settings |
| <kbd>⇧?</kbd> | All the shortcuts |

## Configuration

Settings live in `~/.godiff/godiff.jsonc` (**Godiff → Open Config File…**),
with codiff's names, and apply to open windows as the file changes. The
**Settings** window (<kbd>⌘,</kbd>) changes them in the app, writing the file:

```jsonc
{
  "settings": {
    "codeFontFamily": "",          // e.g. "JetBrains Mono"; empty is SF Mono
    "codeFontSize": 13,
    "codeLineHeight": 0,           // 0 is derived from the font size
    "diffStyle": "split",          // or "unified"
    "editorCommand": "",           // e.g. "zed {file}:{line}"
    "language": "zh",              // or "en", "auto" (the system's)
    "sidebarPosition": "left",     // or "right"
    "showWhitespace": false,
    "theme": "system",             // or "light", "dark"
    "uiFontFamily": "",            // e.g. "Helvetica Neue"; empty is the system's
    "uiFontSize": 0,               // 0 is the system's own (13 on macOS)
    "wordWrap": false
  }
}
```

The app's messages live in `locales/en.json` and `locales/zh-Hans.json`, from
which `go tool mygo generate` writes the typed accessors in
`locales/catalog_gen.go` (committed, so `go build` and `go test` need no CLI).
`mygo`'s own controls and menus say the same language.

Files open in `$GODIFF_EDITOR` or `editorCommand` (`{file}`, `{line}` and
`{repo}` are replaced), else VS Code, else the app the system opens them with.

## Development

```sh
go run ./cmd/godiff       # run the app once, without rebuilding as you edit
go tool mygo dev          # the app, rebuilt as you edit
go build ./...            # the command and every package
go test ./...             # including the views, run without a window
go tool mygo build        # Godiff.app and a disk image in build/
go generate ./...         # the app icon: resources/icon.svg → internal/app/icon.png,
                          # and the macOS asset catalog icon/Assets.car
go tool mygo generate     # the accessors of locales/*.json
go tool mygo i18n check   # check the catalogs
go run ./tools/genfileicons <@pierre/trees package>  # update the file icons
```

`go generate` renders `resources/icon.svg` to the embedded `internal/app/icon.png`
with `tools/genicon`, then builds `icon/Assets.car` from it with Xcode's `actool`
through `tools/genassets`; both outputs are committed, so `go build` and a build
without Xcode need neither. `mygo.json` names the PNG as the app's `icon` and the
catalog as `macos.icon`.

`GODIFF_SNAPSHOTS=<dir> go test ./internal/app` saves PNGs of the views the
tests drive, and
`GODIFF_CAPTURE=<file.png>` makes the app save a picture of its window once
loaded, then quit. `GODIFF_DEBUG=1` logs every git command with its duration, the
frames that take more than 4ms to build, and whenever the main thread keeps
work waiting over 30ms. `GODIFF_NAME=<name>` runs a build apart from the
installed app, which would otherwise take its windows, and
`GODIFF_STARTUP_PROFILE=<file>` writes a CPU profile of the first seconds.

The code is in a few parts:

- `cmd/godiff`: the entry point, a line around `internal/app`. `mygo.json`
  names it in its `main` field, which `go tool mygo` builds and watches.
- `internal/app`: the app and its views: the window and its session
  (`window.go`), the layout (`view.go`, `sidebar.go`, `diffview.go`,
  `commit.go`, `palette.go`), the rows of the diff surface (`rows.go`),
  the Files tab and its viewer (`files.go`, `fileview.go`), find, groups,
  menus and the theme.
- `internal/config`: the settings of `~/.godiff/godiff.jsonc` and the state
  remembered between runs (viewed files, layout, recent repositories).
- `internal/cli`: the `godiff` command the app installs, and the `--cwd`
  option it reads. `internal/editor`: opening a file in the user's editor.
- `internal/git`: the repository through the `git` command: changes,
  history, commits, generated files, file contents (`git cat-file --batch`),
  and the work tree's files and their reading (`files.go`).
- `internal/diff`: parsing patches, and word-level differences.
- `internal/highlight`: syntax highlighting with Chroma.
- `locales`: the app's messages, in English and Chinese, and the accessors
  `go tool mygo generate` writes from them. `tools`: `genicon` and
  `genassets` (the app icon and the macOS catalog), `genfileicons`.
- `internal/fileicon`: the file icons of @pierre/trees, and `internal/proc`
  the process details of each platform.

## Not (yet) carried over from codiff

Editing files in place, definition lookup, `a..b` ranges,
and separate cards for the staged and unstaged parts of a file (Godiff shows
a file's changes against `HEAD` as one).
