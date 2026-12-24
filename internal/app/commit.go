package app

import (
	"strings"
	"unicode/utf8"

	"github.com/easyx-dev/godiff/internal/diff"
	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commitFileItem is a file of the commit view's list, as it shows.
type commitFileItem struct {
	path        string
	name        string
	dir         string
	chosen      bool
	icon        *ui.SVG
	iconColor   s.Color
	submodule   bool
	letter      string
	letterColor s.Color
	counts      bool
	adds, dels  int
}

// toggleCommit shows the commit view, or the review again.
func (w *window) toggleCommit() {
	w.toggleCommitOpen(!w.commitOpenV.Peek())
}

// toggleCommitOpen shows or hides the commit view.
func (w *window) toggleCommitOpen(open bool) {
	if w.commitOpen == open {
		return
	}
	w.commitOpen = open
	w.commitOpenV.Set(open)
	if open {
		w.commitDone = ""
		w.commitErr = ""
		w.commitOutput = ""
		w.commitDoneV.Set("")
		w.commitErrV.Set("")
		w.commitOutputV.Set("")
		w.reconcileCommitPaths()
		w.publishCommitFiles()
	}
}

// reconcileCommitPaths chooses the files new to the list, and forgets
// those gone from it.
func (w *window) reconcileCommitPaths() {
	if w.commitPaths == nil {
		w.commitPaths = map[string]bool{}
	}
	present := map[string]bool{}
	for _, f := range w.files {
		if f.Directory && strings.HasPrefix(f.Path, "Untracked files not shown") {
			continue
		}
		if f.NestedIn != "" {
			// The changes of a submodule's own are committed through its
			// entry, which stages its gitlink.
			continue
		}
		present[f.Path] = true
		if _, ok := w.commitPaths[f.Path]; !ok {
			w.commitPaths[f.Path] = true
		}
	}
	for p := range w.commitPaths {
		if !present[p] {
			delete(w.commitPaths, p)
		}
	}
}

// commitFiles are the files the commit view lists.
func (w *window) commitFiles() []*fileState {
	var out []*fileState
	for _, f := range w.files {
		if _, ok := w.commitPaths[f.Path]; ok {
			out = append(out, f)
		}
	}
	return out
}

// publishCommitFiles gives the commit view's list the files.
func (w *window) publishCommitFiles() {
	w.commitPathsV.Set(w.commitPaths)
	files := w.commitFiles()
	items := make([]commitFileItem, 0, len(files))
	for _, f := range files {
		icon, color := fileIconSVG(f)
		it := commitFileItem{
			path: f.Path, name: f.Name(), dir: f.Dir(), chosen: w.commitPaths[f.Path],
			icon: icon, iconColor: color, submodule: f.Submodule,
			letter: statusLetter(f), letterColor: statusColor(f.Status),
			counts: countable(f), adds: f.Additions, dels: f.Deletions,
		}
		items = append(items, it)
	}
	w.commitFilesV.Set(items)
}

// commitView composes and makes a commit of the files chosen.
func (w *window) commitView(c *ui.Context) {
	w.reconcileCommitPaths()
	chosenOf := func() (chosen, adds, dels int) {
		for _, it := range w.commitFilesV.Get() {
			if it.chosen {
				chosen++
			}
			adds += it.adds
			dels += it.dels
		}
		return
	}
	can := func() bool {
		chosen, _, _ := chosenOf()
		return !w.commitBusyV.Get() && w.commitDoneV.Get() == "" && chosen > 0 && strings.TrimSpace(w.subjectV.Get()) != ""
	}
	submit := func() {
		if can() {
			w.makeCommit()
		}
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Background(pal.appBg)).Children(func() {
		ui.Row().Style(s.Padding(12, 20), s.Gap(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.cardBorder)).Children(func() {
			ui.Text(locales.CommitTitle()).Style(s.FontSize(uiSize(22)))
			ui.Show(func() bool { return w.branchV.Get() != "" }, func() {
				ui.DynamicOn(w.branchV.Get, func(br string) {
					ui.Row().Style(s.Gap(5), s.Padding(3, 8), s.Radius(12), s.Background(pal.ref.Alpha(0.13)), s.TextColor(pal.ref)).Children(func() {
						ui.Icon(iconBranch).Style(s.FontSize(uiSize(13)))
						ui.Text(br).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)))
					})
				})
			})
			ui.RichText(func() {
				ui.Text(func() string {
					_, adds, dels := chosenOf()
					return locales.Files(len(w.commitFilesV.Get())) + " · +" + thousands(adds) + " −" + thousands(dels)
				}).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
			}).Style(s.FontSize(uiSize(13)))
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.MaxWidth(760), s.Width(s.Fill), s.Margin(0, s.AutoMargin), s.Padding(24, 24, 32), s.Gap(10)).Children(func() {
				ui.Show(func() bool { return w.commitDoneV.Get() != "" }, func() {
					ui.Row().Style(s.Gap(10), s.Padding(12, 14), s.Radius(12), s.Background(pal.viewed.Alpha(0.1)),
						s.BorderWidth(1), s.BorderColor(pal.viewed.Alpha(0.25))).Children(func() {
						ui.Icon(iconCheckCircle).Style(s.FontSize(uiSize(20)), s.TextColor(pal.viewed))
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text(func() string { return locales.CommittedFiles(w.committedFilesV.Get()) })
							ui.Textf("%s · onto %s", w.commitDoneV, w.branchV).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted))
						})
					})
				})
				ui.Row().Style(s.Padding(14, 16), s.Radius(14), s.Background(pal.codeBg), s.BorderWidth(1), s.BorderColor(pal.cardBorder),
					s.FocusWithin(s.BorderColor(s.Palette.Accent.Alpha(0.6)), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Accent.Alpha(0.2)}))).Children(func() {
					subj := ui.TextInputBase(w.subjectV).Placeholder(locales.CommitSubject()).OnSubmit(submit)
					subj.Style(s.Font(w.codeFont()), s.FontSize(uiSize(17)), s.Grow(1)).Label(locales.CommitSubjectLabel()).AutoFocus()
				})
				ui.Text(func() string {
					n := utf8.RuneCountInString(w.subjectV.Get())
					return fmtInt(n) + "/50"
				}).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.AlignSelf(s.End),
					s.TextColor(func() s.Color {
						if utf8.RuneCountInString(w.subjectV.Get()) > 50 {
							return pal.ref
						}
						return s.Palette.TextMuted
					}))
				ui.Text(locales.CommitSummaryLabel()).Style(s.FontSize(uiSize(14)), s.Margin(6, 0, 0))
				ui.Row().Style(s.MinHeight(120), s.Padding(12, 14), s.Radius(14), s.Background(pal.codeBg), s.BorderWidth(1), s.BorderColor(pal.cardBorder),
					s.FocusWithin(s.BorderColor(s.Palette.Accent.Alpha(0.6)), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Accent.Alpha(0.2)}))).Children(func() {
					body := ui.TextAreaBase(w.bodyV).Placeholder(locales.CommitSummaryPlaceholder()).Label(locales.CommitSummaryLabel())
					body.Style(s.FontSize(14), s.Grow(1), s.MinHeight(96))
				})
				ui.Row().Style(s.Margin(14, 0, 0)).Children(func() {
					ui.Text(locales.CommitFilesHeading()).Style(s.FontSize(uiSize(14)))
					ui.Spacer()
					ui.Text(func() string {
						chosen, _, _ := chosenOf()
						return locales.CommitSelected(thousands(chosen), thousands(len(w.commitFilesV.Get())))
					}).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(s.Palette.TextMuted))
				})
				ui.Column().Style(s.Radius(14), s.Background(pal.codeBg), s.BorderWidth(1), s.BorderColor(pal.cardBorder), s.Padding(6), s.Gap(2)).Children(func() {
					ui.For(w.commitFilesV, func(it commitFileItem) string { return it.path }, func(it commitFileItem) {
						row := ui.ButtonBase().Style(s.Gap(10), s.Padding(5, 8, 5, 26), s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.hover))).Label(it.path)
						if !it.chosen {
							row.Style(s.Opacity(0.55))
						}
						row.OnClick(func() {
							w.commitPaths[it.path] = !w.commitPaths[it.path]
							w.publishCommitFiles()
						})
						row.Children(func() {
							checkMark(it.chosen, false)
							ui.Icon(it.icon).Style(s.FontSize(uiSize(14)), s.TextColor(it.iconColor))
							ui.RichText(func() {
								ui.Text(it.dir).Style(s.TextColor(s.Palette.TextMuted))
								ui.Text(it.name)
							}).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
							if it.submodule {
								submoduleTag(true)
							}
							ui.Text(it.letter).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.TextColor(it.letterColor))
							if it.counts {
								ui.RichText(func() {
									ui.Text("+" + thousands(it.adds)).Style(s.TextColor(pal.addText))
									ui.Text(" −" + thousands(it.dels)).Style(s.TextColor(pal.delText))
								}).Style(s.Font(w.codeFont()), s.FontSize(uiSize(12)), s.NoShrink(true))
							}
						})
					})
				})
				ui.Show(func() bool { return w.commitOutputV.Get() != "" }, func() {
					ui.Column().Style(s.Margin(10, 0, 0), s.Radius(12), s.BorderWidth(1), s.BorderColor(pal.cardBorder),
						s.Background(pal.codeBg), s.Overflow(s.Clip)).Children(func() {
						ui.Row().Style(s.Padding(6, 6, 6, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.cardBorder)).Children(func() {
							ui.Text(locales.CommitOutput()).Style(s.FontSize(uiSize(13)), s.Grow(1))
							iconButton(iconClose, locales.Dismiss()).Style(s.Width(24), s.Height(24)).OnClick(func() {
								w.commitOutput = ""
								w.commitOutputV.Set("")
							})
						})
						ui.Text(func() string { return w.commitOutputV.Get() }).Style(s.Font(w.codeFont()), s.FontSize(uiSize(13)), s.Padding(10, 12)).Selectable()
					})
				})
			})
		})
		ui.Row().Style(s.Padding(10, 20), s.Gap(12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.cardBorder)).Children(func() {
			ui.Show(func() bool { return w.commitErrV.Get() != "" }, func() {
				ui.Text(func() string { return w.commitErrV.Get() }).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.Danger),
					s.Grow(1), s.Shrink(1), s.MaxLines(2))
			}, func() {
				ui.Text(locales.CommitHint()).Style(s.FontSize(uiSize(13)), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			})
			b := ui.PrimaryButton("").Disabled(func() bool { return !can() })
			b.OnClick(submit)
			b.Children(func() {
				ui.Icon(iconCommit).Style(s.FontSize(uiSize(15)))
				ui.Text(func() string {
					switch {
					case w.commitBusyV.Get():
						return locales.CommitBusy()
					case w.commitDoneV.Get() != "":
						return locales.CommitDone()
					}
					return locales.CommitTitle()
				}).Style(s.SingleLine(true))
				ui.Show(func() bool {
					chosen, _, _ := chosenOf()
					return chosen > 0 && chosen < len(w.commitFilesV.Get())
				}, func() {
					ui.Text(func() string {
						chosen, _, _ := chosenOf()
						return locales.Files(chosen)
					}).Style(s.FontSize(uiSize(12)), s.Padding(1, 6), s.Radius(8), s.Background(colOnAccent))
				})
			})
			ui.Shortcut(ui.Cmd, ui.KeyEnter, submit)
		})
	})
}

// fmtInt writes an int.
func fmtInt(n int) string { return thousands(n) }

// checkMark draws a check box: checked, mixed or empty.
func checkMark(on, mixed bool) {
	box := ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	switch {
	case on:
		box.Style(s.Background(s.Palette.Accent)).Children(func() {
			ui.Icon(iconCheck).Style(s.FontSize(uiSize(12)), s.TextColor(s.Palette.AccentText))
		})
	case mixed:
		box.Style(s.Background(s.Palette.Accent)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(2), s.Radius(1), s.Background(s.Palette.AccentText))
		})
	default:
		box.Style(s.BorderWidth(1.5), s.BorderColor(colBorder), s.Background(pal.codeBg))
	}
}

// makeCommit commits the files chosen.
func (w *window) makeCommit() {
	var paths []string
	count := 0
	for _, f := range w.commitFiles() {
		if !w.commitPaths[f.Path] {
			continue
		}
		count++
		paths = append(paths, f.Path)
		if f.OldPath != f.Path && f.Status == diff.Renamed {
			paths = append(paths, f.OldPath)
		}
	}
	subject := strings.TrimSpace(w.subjectV.Peek())
	body := strings.TrimSpace(w.bodyV.Peek())
	msg := subject + "\n"
	if body != "" {
		msg = subject + "\n\n" + body + "\n"
	}
	w.commitBusy = true
	w.commitBusyV.Set(true)
	w.commitErr = ""
	w.commitErrV.Set("")
	w.commitOutput = ""
	w.commitOutputV.Set("")
	w.background(func() {
		hash, err := w.repo.CommitChanges(msg, paths)
		w.update(func() {
			w.commitBusy = false
			w.commitBusyV.Set(false)
			if err != nil {
				w.commitErr = locales.CommitFailed()
				w.commitErrV.Set(w.commitErr)
				w.commitOutput = errorText(err)
				w.commitOutputV.Set(w.commitOutput)
				return
			}
			w.commitDone = hash
			w.commitDoneV.Set(hash)
			w.committedFiles = count
			w.committedFilesV.Set(count)
			w.subjectV.Set("")
			w.bodyV.Set("")
			// The committed files leave the review.
			w.refresh()
		})
	})
}
