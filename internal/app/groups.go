package app

import (
	"slices"
	"strings"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// groupMode is how the review groups its files: by their kind, or not at
// all.
type groupMode uint8

const (
	groupAuto groupMode = iota // the default: not at all
	groupNone
	groupKind
)

// fileGroup is a group of the files, which show together.
type fileGroup struct {
	key, label string
	summary    string
}

// kind is a kind of file.
type kind struct{ key, label, summary string }

// kinds are the kinds of files, in the order their groups show. The
// labels and summaries say the app's language.
func kinds() []kind {
	return []kind{
		{"docs", locales.GroupDocs(), locales.GroupDocsSummary()},
		{"code", locales.GroupCode(), locales.GroupCodeSummary()},
		{"tests", locales.GroupTests(), locales.GroupTestsSummary()},
		{"config", locales.GroupConfig(), locales.GroupConfigSummary()},
		{"deps", locales.GroupDeps(), locales.GroupDepsSummary()},
		{"generated", locales.GroupGenerated(), locales.GroupGeneratedSummary()},
		{"other", locales.GroupOther(), locales.GroupOtherSummary()},
	}
}

// kindOf returns the index in kinds of a file's kind. The first rule that
// matches wins: a document under .github is a document.
func kindOf(f *diff.File) int {
	ks := kinds()
	index := func(key string) int {
		return slices.IndexFunc(ks, func(k kind) bool { return k.key == key })
	}
	if f.Directory {
		return index("generated")
	}
	if f.Binary {
		return index("other")
	}
	p := strings.ToLower(f.Path)
	parts := strings.Split(p, "/")
	base, dirs := parts[len(parts)-1], parts[:len(parts)-1]
	inDir := func(names ...string) bool {
		for _, d := range dirs {
			if slices.Contains(names, d) {
				return true
			}
		}
		return false
	}
	ext := ""
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		ext = base[i:]
	}
	switch {
	case ext == ".md" || ext == ".mdx" || ext == ".mdc" || ext == ".rst" || ext == ".adoc",
		inDir("docs"), strings.HasPrefix(base, "readme"):
		return index("docs")
	case strings.Contains(base, ".test.") || strings.Contains(base, ".spec."),
		inDir("__tests__", "test", "tests", "testdata"),
		strings.HasSuffix(base, "_test.go"), strings.HasSuffix(base, "_test.py"), strings.HasPrefix(base, "test_") && ext == ".py",
		strings.HasSuffix(base, "_spec.rb"):
		return index("tests")
	case len(dirs) == 0 && (strings.Contains(base, ".config.") || strings.HasPrefix(base, ".git") ||
		strings.HasPrefix(base, ".") && (strings.HasSuffix(base, "rc") || strings.Contains(base, "rc."))),
		len(dirs) > 0 && dirs[0] == ".github",
		strings.HasPrefix(base, "tsconfig") && ext == ".json",
		base == "dockerfile", base == ".dockerignore", base == "makefile",
		strings.HasPrefix(base, "docker-compose") && (ext == ".yml" || ext == ".yaml"):
		return index("config")
	case slices.Contains([]string{"package.json", "pnpm-workspace.yaml", "cargo.toml", "go.mod", "gemfile", "requirements.txt"}, base):
		return index("deps")
	case f.Generated, inDir("dist"), ext == ".lock", strings.Contains(base, ".generated."):
		return index("generated")
	}
	return index("code")
}

// grouping returns how the files group now: as the user chose, else not
// at all.
func (w *window) grouping() groupMode {
	if w.groupPref != groupAuto {
		return w.groupPref
	}
	return groupNone
}

// setGrouping groups the files another way.
func (w *window) setGrouping(mode groupMode) {
	w.groupPref = mode
	w.groupingV.Set(mode)
	w.regroup()
}

// regroup groups the files, and orders them by their groups: the tree,
// the surface and the hunks follow the order.
func (w *window) regroup() {
	path := func(i int) string {
		if i >= 0 && i < len(w.files) {
			return w.files[i].Path
		}
		return ""
	}
	current, selected := path(w.current), path(w.selFile)
	w.groups = nil
	for _, f := range w.files {
		f.group = -1
	}
	switch w.grouping() {
	case groupKind:
		ks := kinds()
		used := make([]int, len(ks))
		for i := range used {
			used[i] = -1
		}
		// The changes of a submodule's own are of the submodule's kind.
		kindOfPath := map[string]int{}
		ranks := make([]int, len(w.files))
		for _, f := range w.files {
			if f.Submodule {
				kindOfPath[f.Path] = kindOf(f.File)
			}
		}
		for i, f := range w.files {
			ranks[i] = kindOf(f.File)
			if k, ok := kindOfPath[f.NestedIn]; ok && f.NestedIn != "" {
				ranks[i] = k
			}
		}
		// The groups in the kinds' order, the empty ones left out.
		for k := range ks {
			if slices.Contains(ranks, k) {
				used[k] = len(w.groups)
				w.groups = append(w.groups, fileGroup{key: ks[k].key, label: ks[k].label, summary: ks[k].summary})
			}
		}
		for i, f := range w.files {
			f.group = used[ranks[i]]
		}
	}
	slices.SortStableFunc(w.files, func(a, b *fileState) int {
		if a.group != b.group {
			return a.group - b.group
		}
		// A submodule's entry comes before every file under it, however
		// deep, not only before those beside it.
		if a.Submodule && strings.HasPrefix(b.Path, a.Path+"/") {
			return -1
		}
		if b.Submodule && strings.HasPrefix(a.Path, b.Path+"/") {
			return 1
		}
		return git.ComparePaths(sortPath(a), sortPath(b))
	})
	w.current, w.selFile = 0, -1
	for i, f := range w.files {
		if f.Path == current {
			w.current = i
		}
		if f.Path == selected {
			w.selFile = i
		}
	}
	w.currentV.Set(w.current)
	if w.selFile < 0 {
		w.selHunk = -1
	}
	w.selFileV.Set(w.selFile)
	w.selHunkV.Set(w.selHunk)
	w.matchesFor = "\x00" // find again
	w.publishFiles()
	w.buildTree()
	w.publishTree()
	w.publishRows()
}

// sortPath is a file's path as the tree lists it: a submodule's entry
// sorts as the directory of its own changes, before the files under it.
func sortPath(f *fileState) string {
	if f.Submodule {
		return f.Path + "/"
	}
	return f.Path
}

// groupFiles returns the indices of a group's files.
func (w *window) groupFiles(gi int) []int {
	var out []int
	for i, f := range w.files {
		if f.group == gi {
			out = append(out, i)
		}
	}
	return out
}

// revealGroup scrolls the surface to a group's header.
func (w *window) revealGroup(gi int) {
	for r := range w.rows {
		if w.rows[r].kind == rowGroup && int(w.rows[r].gap) == gi {
			w.scrollDiffTo(r, s.Start)
			w.setCurrent(int(w.rows[r].file))
			return
		}
	}
}

// scopeItem is a chip of the scope bar: a group of the files.
type scopeItem struct {
	key, label, summary string
	viewed, total       int
	active, done        bool
}

// publishScope gives the scope bar the groups of the files.
func (w *window) publishScope() {
	if len(w.groups) == 0 {
		w.scopeV.Set(nil)
		return
	}
	items := make([]scopeItem, len(w.groups))
	active := -1
	if w.current >= 0 && w.current < len(w.files) {
		active = w.files[w.current].group
	}
	counts := make([]int, len(w.groups))
	for i, f := range w.files {
		if f.group < 0 || f.group >= len(counts) {
			continue
		}
		counts[f.group]++
		if w.isViewed(f) {
			items[f.group].viewed++
		}
		_ = i
	}
	for gi := range w.groups {
		g := &w.groups[gi]
		items[gi].key, items[gi].label, items[gi].summary = g.key, g.label, g.summary
		items[gi].total = counts[gi]
		items[gi].active = gi == active
		items[gi].done = items[gi].viewed == items[gi].total && items[gi].total > 0
	}
	w.scopeV.Set(items)
}

// scopeBar shows the groups as chips, with how many of their files were
// viewed; a chip scrolls to its group.
func (w *window) scopeBar(c *ui.Context) {
	ui.Show(func() bool { return len(w.scopeV.Get()) > 0 }, func() {
		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.NoShrink(true), s.Padding(8, 12, 0)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.For(w.scopeV, func(it scopeItem) string { return it.key }, func(it scopeItem) {
					gi := slices.IndexFunc(w.groups, func(g fileGroup) bool { return g.key == it.key })
					tip := it.label
					if it.summary != "" {
						tip += ": " + it.summary
					}
					b := ui.ButtonBase().Style(s.Height(26), s.Padding(0, 10, 0, 8), s.Gap(6), s.Radius(13), s.BorderWidth(1), s.BorderColor(colChipBorder2), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.hover))).Label(it.label).Tooltip(tip)
					if it.active {
						b.Style(s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderColor(s.Palette.Accent.Alpha(0.45)))
					}
					b.OnClick(func() {
						if gi >= 0 {
							w.revealGroup(gi)
						}
					})
					b.Children(func() {
						ui.Icon(iconLayers).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
						ui.Text(it.label).Style(s.FontSize(uiSize(13)), s.SingleLine(true))
						count := ui.Textf("%d/%d", it.viewed, it.total).Style(s.Font(w.codeFont()), s.FontSize(uiSize(10)), s.TextColor(s.Palette.TextMuted))
						if it.done {
							count.Style(s.TextColor(pal.viewed))
						}
					})
				})
			})
		})
	})
}

// groupRow is the header of a group on the surface: its name, why it is,
// and how much of it was viewed.
func (w *window) groupRow(c *ui.Context, gi int) {
	if gi < 0 || gi >= len(w.groups) {
		ui.Box().Style(s.Height(0))
		return
	}
	g := &w.groups[gi]
	files := w.groupFiles(gi)
	viewed, adds, dels := 0, 0, 0
	allCollapsed := true
	for _, i := range files {
		f := w.files[i]
		if w.isViewed(f) {
			viewed++
		}
		if !f.collapsed {
			allCollapsed = false
		}
		if f.NestedIn == "" && countable(f) {
			adds += f.Additions
			dels += f.Deletions
		}
	}
	ui.Column().Style(s.Padding(20, 2, 0), s.Gap(4), s.Background(pal.appBg)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Icon(iconLayers).Style(s.FontSize(uiSize(15)), s.TextColor(s.Palette.TextMuted))
			ui.Text(g.label).Style(s.FontSize(uiSize(15)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			ui.RichText(func() {
				ui.Text(locales.Files(len(files)) + " · ").Style(s.TextColor(s.Palette.TextMuted))
				ui.Text("+" + thousands(adds)).Style(s.TextColor(pal.addText))
				ui.Text(" −" + thousands(dels)).Style(s.TextColor(pal.delText))
			}).Style(s.FontSize(uiSize(13)), s.NoShrink(true))
			ui.Spacer()
			count := ui.Text(locales.GroupViewed(thousands(viewed), thousands(len(files)))).Style(s.FontSize(uiSize(13)),
				s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			if viewed == len(files) && viewed > 0 {
				count.Style(s.TextColor(pal.viewed))
			}
			label := locales.CollapseGroup()
			if allCollapsed {
				label = locales.ExpandGroup()
			}
			b := ui.ButtonBase().Style(s.Padding(3, 8), s.Radius(6), s.Hover(s.Background(pal.hover)), s.Cursor(s.CursorPointer)).Label(label + " " + g.label)
			b.OnClick(func() {
				for _, i := range files {
					w.files[i].collapsed = !allCollapsed
				}
				w.publishRows()
				w.publishTree()
			})
			b.Children(func() {
				ui.Text(label).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
			})
		})
		if g.summary != "" {
			ui.Text(g.summary).Style(s.FontSize(uiSize(14)), s.TextColor(s.Palette.Text.Alpha(0.8)), s.Padding(0, 0, 0, 23)).Selectable()
		}
	})
}

// groupControl chooses how the files group: not at all, or by kind.
func (w *window) groupControl(c *ui.Context) {
	modes := []groupMode{groupNone, groupKind}
	initial := max(slices.Index(modes, w.grouping()), 0)
	choice := ui.NewSignal(initial)
	seg := ui.SegmentedBase(choice)
	seg.Group.Style(s.Padding(2), s.Gap(2), s.Radius(8), s.Background(colTrack)).Label(locales.ViewGroupFiles()).Children(func() {
		for _, it := range []struct {
			icon *ui.SVG
			name string
		}{{iconList, locales.NoGroups()}, {iconLayers, locales.GroupByKindLabel()}} {
			seg.Segment().Style(s.Width(30), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Checked(s.Background(s.Palette.Surface), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadowSoft}), s.TextColor(s.Palette.Text)), s.Hover(s.Background(colChip))).Label(it.name).Tooltip(it.name).Children(func() {
				ui.Icon(it.icon).Style(s.FontSize(uiSize(15)))
			})
		}
	})
	ui.Watch(choice.Get, func(v, prev int) {
		if v == prev || v < 0 || v >= len(modes) {
			return
		}
		if modes[v] != w.grouping() {
			w.setGrouping(modes[v])
		}
	})
	ui.Watch(func() groupMode { return w.groupingV.Get() }, func(mode, _ groupMode) {
		want := max(slices.Index(modes, mode), 0)
		if choice.Peek() != want {
			choice.Set(want)
		}
	})
}
