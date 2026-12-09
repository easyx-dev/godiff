package app

import (
	"slices"
	"strings"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/internal/git"
	"github.com/easyx-dev/godiff/locales"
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
	w.regroupSoon()
}

// regroupSoon groups the files again as the next frame starts: the list
// may be building rows of the files in their order now.
func (w *window) regroupSoon() {
	w.regroupPending = true
	w.invalidate()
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
	if w.selFile < 0 {
		w.selHunk = -1
	}
	w.matchesFor = "\x00" // find again
	w.buildTree()
	w.rowsDirty = true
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
	if w.rowsDirty {
		w.buildRows()
	}
	for r := range w.rows {
		if w.rows[r].kind == rowGroup && int(w.rows[r].gap) == gi {
			w.list.ScrollTo(r, ui.Start)
			w.current = int(w.rows[r].file)
			w.revealedAt = w.now
			return
		}
	}
}

// scopeBar shows the groups as chips, with how many of their files were
// viewed; a chip scrolls to its group.
func (w *window) scopeBar(c *ui.Context, pal *palette) {
	if len(w.groups) == 0 {
		return
	}
	t := c.Theme()
	active := -1
	if w.current >= 0 && w.current < len(w.files) {
		active = w.files[w.current].group
	}
	viewed := make([]int, len(w.groups))
	total := make([]int, len(w.groups))
	for _, f := range w.files {
		if f.group < 0 {
			continue
		}
		total[f.group]++
		if w.isViewed(f) {
			viewed[f.group]++
		}
	}
	ui.ScrollHorizontal(c).Shrink(0).Padding(8, 12, 0).Children(func() {
		ui.Row(c).Gap(6).Children(func() {
			for gi := range w.groups {
				g := &w.groups[gi]
				tip := g.label
				if g.summary != "" {
					tip += ": " + g.summary
				}
				b := ui.ButtonBase(c.Key(g.key)).Height(26).Padding(0, 10, 0, 8).Gap(6).Radius(13).Label(g.label).Tooltip(tip).
					Border(1, colChipBorder2).Shrink(0)
				switch {
				case gi == active:
					b.Background(t.Accent.Alpha(0.14)).Border(1, t.Accent.Alpha(0.45))
				case b.Hovered():
					b.Background(pal.hover)
				}
				if b.Clicked() {
					w.revealGroup(gi)
				}
				done := viewed[gi] == total[gi] && total[gi] > 0
				b.Children(func() {
					ui.Icon(c, iconLayers).FontSize(uiSize(13)).TextColor(t.TextMuted)
					ui.Text(c, g.label).FontSize(uiSize(13)).SingleLine()
					count := ui.Textf(c, "%d/%d", viewed[gi], total[gi]).Font(w.codeFont()).FontSize(uiSize(10)).TextColor(t.TextMuted)
					if done {
						count.TextColor(pal.viewed)
					}
				})
			}
		})
	})
}

// groupRow is the header of a group on the surface: its name, why it is,
// and how much of it was viewed.
func (w *window) groupRow(c *ui.Context, pal *palette, gi int) {
	t := c.Theme()
	if gi < 0 || gi >= len(w.groups) {
		ui.Box(c).Height(0)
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
	ui.Column(c).Padding(20, 2, 0).Gap(4).Background(pal.appBg).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Icon(c, iconLayers).FontSize(uiSize(15)).TextColor(t.TextMuted)
			ui.Text(c, g.label).FontSize(uiSize(15)).SingleLine().Shrink(1).MinWidth(0)
			ui.RichText(c,
				ui.Span{Text: locales.Files(len(files)) + " · ", Color: t.TextMuted},
				ui.Span{Text: "+" + thousands(adds), Color: pal.addText},
				ui.Span{Text: " −" + thousands(dels), Color: pal.delText},
			).FontSize(uiSize(13)).Shrink(0)
			ui.Spacer(c)
			count := ui.Text(c, locales.GroupViewed(thousands(viewed), thousands(len(files)))).FontSize(uiSize(13)).TextColor(t.TextMuted).Shrink(0)
			if viewed == len(files) && viewed > 0 {
				count.TextColor(pal.viewed)
			}
			label := locales.CollapseGroup()
			if allCollapsed {
				label = locales.ExpandGroup()
			}
			b := ui.ButtonBase(c).Padding(3, 8).Radius(6).Label(label + " " + g.label).Children(func() {
				ui.Text(c, label).FontSize(uiSize(13)).TextColor(t.TextMuted)
			})
			if b.Hovered() {
				b.Background(pal.hover)
			}
			if b.Clicked() {
				for _, i := range files {
					w.files[i].collapsed = !allCollapsed
				}
				w.rowsDirty = true
			}
		})
		if g.summary != "" {
			ui.Text(c, g.summary).FontSize(uiSize(14)).TextColor(t.Text.Alpha(0.8)).Selectable().Padding(0, 0, 0, 23)
		}
	})
}

// groupControl chooses how the files group: not at all, or by kind.
func (w *window) groupControl(c *ui.Context, pal *palette) {
	t := c.Theme()
	modes := []groupMode{groupNone, groupKind}
	current := slices.Index(modes, w.grouping())
	choice := current
	seg := ui.SegmentedBase(c, &choice, len(modes))
	seg.Track.Padding(2).Gap(2).Radius(8).Background(colTrack).Label(locales.ViewGroupFiles()).Children(func() {
		for i, it := range []struct {
			icon *ui.SVG
			name string
		}{{iconList, locales.NoGroups()}, {iconLayers, locales.GroupByKindLabel()}} {
			s := seg.Segment(i).Size(30, 24).Radius(6).Center().Label(it.name).Tooltip(it.name).TextColor(t.TextMuted).Cursor(ui.CursorPointer)
			if i == current {
				s.Background(pal.headerBg).Shadow(0, 1, 2, 0, colShadowSoft).TextColor(t.Text)
			}
			s.OnClick(func() { w.setGrouping(modes[i]) })
			s.Children(func() { ui.Icon(c, it.icon).FontSize(uiSize(15)) })
		}
	})
}
