---
name: mygo-maintenance
description: Maintain Go applications using github.com/egoist/mygo, including UI changes, crash fixes, and dependency upgrades. Apply MyGo-specific retained-view, signal, style, list and testing practices.
---

# MyGo app maintenance

This repository is Godiff (`github.com/easyx-dev/godiff`), a native Git diff viewer whose interface MyGo draws. These rules govern how `internal/app` and the other packages use package `ui`; see `AGENTS.md` for the project's own conventions.

Check the app's pinned MyGo version and existing conventions before changing APIs. Locate its source with `go list -m -f '{{.Dir}}' github.com/egoist/mygo`; read `docs/ui/README.md`, `docs/ui/views.md` and the guide of the widget at hand (`list.md`, `tree.md`, `dialog.md`, `input.md`, ...) and the implementation comments. Read `docs/ui/migration.md` for major-version upgrades (for example `0.x` to `1.0` or `1.x` to `2.x`). Confirm API availability against the pinned source.

## The retained model (1.0)

- A view is a plain function that **runs once**, as the window opens, and makes elements that last as long as the window. Nothing runs again for every frame, so a plain `if`, `for` or `.Get()` in a view body reads only what was there when it ran. `go tool mygo vet .` reports these reads.
- **State is signals** (`ui.NewSignal`, `ui.NewMemo`, `ui.NewSet`). `Get` reads and follows inside a binding, memo or effect; `Peek` reads once on purpose; `Set` writes. Window values (`c.Theme()`, `c.Preferences()`, `c.TitleBar()`, `c.Now()`) are read as signals are; read them in a function given to an element, a memo or an effect, style colors with `s.Palette`, or read once with `ui.Untrack`.
- **Properties bind:** a property takes a value, a signal, a memo or a function giving one (`ui.Text(func() string { ... })`, `Disabled(func() bool { ... })`, `ui.Textf("%d", count)`).
- **Structure that changes is an element too:** `ui.Show(cond, then, else)`, `ui.For(items, key, row)`, `ui.Dynamic(fn)`, `ui.DynamicOn(key, fn)`. Dialogs and overlays (`ui.DialogBase(open, ...)`) are registered unconditionally with their open signal, or their content is missing when they open.
- **Effects and watches:** `ui.Watch(get, func(v, prev T))` runs its apply as the value changes and may write signals, for model side effects of a signal; `ui.Effect(func() { ... })` applies as what it reads changes (drawing or setting a value outside the window) and may not write signals.
- **Handlers** (`OnClick`, `OnKey`, `OnSubmit`, `OnChange`, `ui.Shortcut`) run between frames and change signals. Write signals on the main thread: `w.update(fn)`/`c.Post` from goroutines (`w.background` in this app), and reject stale results by generation as `window.load` does.

## This app's conventions

- Model fields hold the values; a signal beside a field has a `V` suffix, and a change goes through the field's setter or `publish*` method (`setTab`, `setCurrent`, `publishRows`, `publishTree`, `publishHistory`, `publishBrowse`, ...), which sets the signal. Views read only the signals.
- `publishRows` bumps `w.rev` on every row, so the diff list makes the rows in view anew with what changed in their fields. Keep list item types comparable values that carry what they draw; a changed item is rebuilt, a kept key is not.
- `ui.Context` and its services are captured while the view or handler runs; keep them out of app state and workers. `ui.Current()` is available while the view is made and in handlers and effects.
- Sizes go through `uiSize(n)`, a binding that scales with the theme's type size, and `w.codeFont()`/`w.codeSize()` for code.

## Styles, elements and chaining

- Looks are attributes of package `style` (`s`): `.Style(s.Width(s.Fill), s.Padding(16), s.Background(pal.appBg))`. `s.Of` bundles attributes, later ones win, each sets exactly its value, and states (`s.Hover`, `s.Pressed`, `s.Focused`, `s.FocusWithin`, `s.Checked`, `s.Disabled`) are attributes too. `s.Dynamic(func() s.Attr)` binds a style. A zero `s.Color` or `s.Edges` literal has `set=false` and is ignored; use `s.LightDark(light, dark)` in a package palette.
- Element methods are not style attributes: `.Label`, `.Tooltip`, `.Disabled(fn)`, `.FocusRing(false)`, `.Menu`/`.ContextMenu`, `.OnClick`, and so on. Chain type-specific widget methods first, then `.Style(...)`, then element methods: some element methods return `ui.Element`, losing the widget type (`.Label`, `.FocusRing` and `.TrackScroll` return `ui.Element`; `.Select` and `.RowStyle` return the list), so call those as statements or assign the widget before calling them.
- Grid tracks are `s.Columns(s.Repeat(2, s.Fr(1)))`; stripes are `ui.GradientFill(ui.Stripes{...})` inside `.Style`. Dynamic edges: `s.Padding(func() s.Edges { return s.Pad(top, right, bottom, left) })`.

## Lists, trees and scrolling

- `ui.List(items, key, func(item, r ui.ListRow) { ... })` makes only the rows in view. Give it a bounded height (`s.Grow(1)`, `s.Height`), never a `ScrollView` around it. `.Select(sel)`, `.SelectMany(set)`, `.OnActivate`, `.RowStyle`, `.RowHeight`, `.TrackScroll(state)`; `Visible()`, `ScrollTo(i, align)`.
- A list that chooses rows takes presses: a press (pointer down) chooses the row, and the list takes the focus. Attaching `OnClick` to the row content makes it the press target and breaks press selection; attach click handlers to `r.Element()` (the list's row element) instead. `row.OnClick` is fine only on lists that do not `.Select`.
- A `s.Hover(s.Background(...))` in `.RowStyle(...)` overrides the chosen row's accent fill while hovered. Keep `RowStyle` free of hover fills on selectable lists and put the hover background on the row content behind `s.Dynamic(func() s.Attr { if r.Selected() { return s.Of() }; return s.Hover(...) })`.
- Scrolling state: `st := ui.NewScrollState()` on the window, `.TrackScroll(st)` on the `ScrollView`, `List` or `GridView`; read `st.X()`/`Y()` in bindings, scroll with `st.ScrollTo(x, y, anim...)`. A state outlives its container and restores the place (and the list's top row) when bound again: call `st.ScrollTo(0, 0)` when new content must start at the top, as `switchTo` does.
- Do not call `.OnScroll` on a virtual `List` to handle the wheel: it replaces the list's own wheel handler (`appScroll`) and the list stops scrolling. Attach `OnScroll` to a container around the list (as `diffSurface` does) and return `false` to pass the scroll on.
- `ui.Tree`, `ui.TreeBase` and `r.Arrow()` exist for expandable hierarchies; this app's sidebar trees are `ui.List`s over flattened `treeRow` values (`tree.go`), which keep the old press-selects, click-toggles behavior.

## Inputs, menus and shortcuts

- Widgets that edit a value take its signal: `ui.TextInputBase(sig).Placeholder(...).Label(...).OnChange(fn).OnSubmit(fn)`. `OnChange` runs after the user changed the value. `.AutoFocus()` takes the focus as it is made; `FocusRing(false)` hides the ring only.
- `ui.Shortcut(mods, key, fn)` for window keys (it steps aside for plain letter shortcuts while a text input has the focus); `list.OnShortcut(...)` for keys owned by a list. Menus: `.Menu(func(m *ui.Menu))` / `.ContextMenu(...)`.

## Theme and type size

- Colors follow the appearance through `s.Palette` and the app's `s.LightDark` palette. `c.SetTheme(t)` stops following the system appearance; `c.SetTheme(nil)` follows it again. A custom font or type size that must keep following the appearance uses `c.SetThemes(light, dark)` built from `ui.LightTheme()` and `ui.DarkTheme()` (`applyUIType`), and `c.SetThemes(nil, nil)` goes back to the defaults. In a Tester, record the system appearance with `tt.SetDark(false)` for themes to follow it.

## Verification

- Reproduce UI failures with `ui.NewTester(view, w, h)`: `tt.Frame()`, `Click`/`ClickAt`/`RightClick`, `Press`/`Release`/`MoveTo`/`Scroll`, `Key`, `SetDark`, `Advance`, and `Find`, `HasText`, `Texts`, `Focused`, `Image`. Windows in tests have `w.win == nil`, where `w.background` runs at once unless `w.hold` queues work for frames to run between (as `window_test.go` does).
- Run `go tool mygo vet .` (signals read in view bodies, stored build values, goroutine captures), `go test ./...` (CI uses `CGO_ENABLED=0 go test ./...`; add `-race` when changing shared state), `go tool mygo generate` after changing `locales/*.json` (never hand-edit `locales/catalog_gen.go`), `go tool mygo i18n check`, and `gofmt -l .`; inspect rendered output or the native app when changing layout or platform behavior.
- For upgrades: preview with `go tool mygo migrate-ui .`, apply with `-write`, then review every file by hand --- persistent state that was app fields becomes signals and publish methods, loop closures that captured build values become `For` keys or bound functions, and `OnScroll`/`RowStyle`/`Select` interactions as noted above need a test. Re-run the full set of checks and report remaining platform-specific verification limits.
