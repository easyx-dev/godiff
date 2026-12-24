package app

import (
	"time"

	"github.com/easyx-dev/godiff/locales"
	s "github.com/egoist/mygo/style"
)

// setTab shows a sidebar tab.
func (w *window) setTab(tab int) {
	w.tab = tab
	w.tabV.Set(tab)
}

// setCurrent makes a file the one shown at the top of the surface.
func (w *window) setCurrent(i int) {
	w.current = i
	w.currentV.Set(i)
}

// publishFiles gives the files to the view.
func (w *window) publishFiles() { w.filesV.Set(w.files) }

// publishRows builds the rows of the surface from the state and gives
// them to the view. Each publish marks the rows anew, so that the rows in
// view show what changed in their fields.
func (w *window) publishRows() {
	w.buildRows()
	w.rev++
	for i := range w.rows {
		w.rows[i].rev = w.rev
	}
	w.rowsV.Set(w.rows)
	w.publishScope()
}

// publishTree gives the rows of the changes' tree to the view.
func (w *window) publishTree() {
	w.treeRowsV.Set(w.visibleTree())
}

// publishHistory gives the commits of the History tab to the view.
func (w *window) publishHistory() {
	entries := make([]historyEntry, 0, len(w.history)+1)
	q := lowerTrim(w.historyFilter)
	if q == "" {
		entries = append(entries, historyEntry{key: "local", local: true, subject: locales.UncommittedChanges(), label: locales.UncommittedChanges()})
	}
	src := w.source
	now := time.Now()
	for i := range w.history {
		cm := &w.history[i]
		if q != "" && !historyMatches(cm, q) {
			continue
		}
		when := w.commitTimes[cm.Hash]
		if when.at != now.Truncate(time.Minute) {
			// Formatted once a minute.
			when = commitTime{at: now.Truncate(time.Minute), ago: relativeTime(now, cm.Time), full: cm.Time.Format("Mon Jan 2 15:04:05 2006")}
			w.commitTimes[cm.Hash] = when
		}
		e := historyEntry{key: cm.Hash, short: cm.Short, subject: cm.Subject, author: cm.Author,
			when: when.ago, full: when.full, label: cm.Subject}
		if src.kind == sourceCommit && src.ref == cm.Hash {
			e.chosen = true
		}
		entries = append(entries, e)
	}
	for i := range entries {
		if entries[i].key == "local" && (src.kind == sourceWorkingTree || src.kind == sourceBranch) {
			entries[i].chosen = true
		}
	}
	w.historyV.Set(entries)
	sel := ""
	for _, e := range entries {
		if e.chosen {
			sel = e.key
		}
	}
	if w.historySelV.Peek() != sel {
		w.historySelV.Set(sel)
	}
}

// scrollDiffTo scrolls the surface to row i.
func (w *window) scrollDiffTo(i int, align s.Alignment) {
	if w.diffListEl != nil {
		w.diffListEl.ScrollTo(i, align)
	}
}

// askHistoryFocus is set when the history list is to take the focus as
// it is made.
func (w *window) takeHistoryFocus() bool {
	f := w.focusHistory
	w.focusHistory = false
	return f
}

// diffRowState is what the diff list needs to know about the visible
// range: the file at the top.
func (w *window) fileAtTop() int {
	if w.diffListEl == nil {
		return -1
	}
	first, last := w.diffListEl.Visible()
	if last < first {
		return -1
	}
	for i := max(first, 0); i < len(w.rows) && i <= last; i++ {
		r := w.rows[i]
		if r.kind == rowCommit || r.kind == rowGroup || int(r.file) >= len(w.files) {
			continue
		}
		return int(r.file)
	}
	return -1
}

// setSelHunk selects the hunk of a file gone to with j and k.
func (w *window) setSelHunk(file, hunk int) {
	w.selFile, w.selHunk = file, hunk
	w.selFileV.Set(file)
	w.selHunkV.Set(hunk)
}

// syncSettings mirrors the global settings into the window: called as the
// settings change.
func (w *window) syncSettings() {
	s := settingsV.Peek()
	if s != w.settings {
		w.applySettings(s)
	}
}
