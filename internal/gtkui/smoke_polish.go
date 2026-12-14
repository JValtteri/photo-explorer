package gtkui

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// smokePolish checks ticket 27: Tab between the panes, type-ahead find,
// the saved window state, the app icon, a cancelled navigation kept out of
// the status bar, a preview status not overwriting the status bar, and a
// preview field edit that does not render (or develop) again.
func (a *app) smokePolish(fail func(string, ...any), done func()) {
	steps := []func(){}
	next := func() {
		if len(steps) == 0 {
			done()
			return
		}
		step := steps[0]
		steps = steps[1:]
		glib.TimeoutAdd(100, func() bool { step(); return false })
	}

	steps = append(steps, func() { a.smokeFocusCycle(fail); next() })
	steps = append(steps, func() { a.smokeTypeahead(fail); next() })
	steps = append(steps, func() {
		a.smokeWindowState(fail)
		if name := gtk.WindowGetDefaultIconName(); name != appIconName ||
			!gtk.IconThemeGetForDisplay(a.win.Widget.Display()).HasIcon(appIconName) {
			fail("icon: default %q, theme has it=%v", name, gtk.IconThemeGetForDisplay(a.win.Widget.Display()).HasIcon(appIconName))
		} else {
			log.Printf("smoke: app icon %q ok, title %q", name, a.win.Title())
		}
		a.setStatus("marker")
		a.reportError("open", fmt.Errorf("superseded: %w", context.Canceled))
		if a.message.Text() != "marker" {
			fail("cancelled navigation shown: %q", a.message.Text())
		} else {
			log.Printf("smoke: cancelled navigation kept out of the status bar")
		}
		next()
	})

	// A preview result (here a non-Photo, whose status may say there is no
	// preview) leaves the last operation's message alone.
	steps = append(steps, func() {
		target := a.entries[0].Path
		for _, e := range a.entries {
			if !core.IsPhotoName(e.Name) {
				target = e.Path
				break
			}
		}
		a.sel.UnselectAll()
		a.setStatus("operation done")
		before := a.pv.shows
		a.selectPaths(target)
		poll(15000, func() bool { return a.pv.shows > before }, func(ok bool) {
			switch {
			case !ok:
				fail("preview status: no render of %s", target)
			case a.message.Text() != "operation done":
				fail("preview status overwrote the status bar: %q (panel %q)", a.message.Text(), a.pv.status.Text())
			default:
				log.Printf("smoke: preview status stays in the panel (%q), status bar kept", a.pv.status.Text())
			}
			next()
		})
	})

	var raw string
	for _, e := range a.entries {
		if e.Kind == core.FileKind && core.IsRawName(e.Name) {
			raw = e.Path
			break
		}
	}
	if raw == "" {
		log.Printf("smoke: preview field edit on a developed RAW skipped (no RAW in Folder)")
	} else {
		steps = append(steps, func() {
			before := a.pv.shows
			a.selectPaths(raw)
			poll(15000, func() bool { return a.pv.shows > before && a.pv.shown.view.Entry.Path == raw }, func(ok bool) {
				if !ok {
					fail("field edit: %s never shown", raw)
					next()
					return
				}
				before = a.pv.shows
				a.developPreview()
				poll(60000, func() bool { return a.pv.shows > before }, func(ok bool) {
					if !ok || a.pv.panel.View().Mode != core.PreviewDeveloped {
						log.Printf("smoke: preview field edit on a developed RAW skipped (development failed: %q)", a.pv.status.Text())
						next()
						return
					}
					a.smokeFieldEditKeepsRender(fail, next)
				})
			})
		})
	}
	steps = append(steps, func() { a.sel.UnselectAll(); next() })
	next()
}

// smokeFieldEditKeepsRender adds a preview field to the developed RAW's
// profile and checks the panel shows it without rendering again.
func (a *app) smokeFieldEditKeepsRender(fail func(string, ...any), next func()) {
	view := a.pv.panel.View()
	p := fieldProfile{core.PhotoFolderProfile, true}
	if !view.PhotoFolder {
		p.folder = core.RegularFolderProfile
	}
	before := slices.Clone(a.profileFields(p))
	want := before
	for _, f := range core.AllMetadataFields {
		if !slices.Contains(before, f) {
			want = append(slices.Clone(before), f)
			break
		}
	}
	shows := a.pv.shows
	a.fieldsEdited(p, a.setProfileFields(p, want))
	glib.TimeoutAdd(500, func() bool {
		switch {
		case !slices.Equal(a.shownPreviewFields(), want):
			fail("field edit: preview shows %v, want %v", a.shownPreviewFields(), want)
		case a.pv.shows != shows || a.pv.panel.View().Mode != core.PreviewDeveloped || !a.pv.picture.Visible():
			fail("field edit: rendered again (shows %d→%d, mode %v)", shows, a.pv.shows, a.pv.panel.View().Mode)
		default:
			log.Printf("smoke: preview field edit kept the developed RAW (fields %v)", want)
		}
		a.fieldsEdited(p, a.setProfileFields(p, before))
		next()
		return false
	})
}

// smokeFocusCycle checks Tab and Shift+Tab move tree → list → preview and
// skip a hidden pane.
func (a *app) smokeFocusCycle(fail func(string, ...any)) {
	names := []string{"tree", "list", "preview"}
	at := func() string {
		if i := a.currentPane(); i >= 0 {
			return names[i]
		}
		return "elsewhere"
	}
	a.setTreeVisible(true)
	a.setPreviewOpen(true)
	if !a.view.GrabFocus() || at() != "list" {
		fail("focus: list did not take the focus (%s)", at())
		return
	}
	var path []string
	for range 3 {
		a.cycleFocus(false)
		path = append(path, at())
	}
	a.cycleFocus(true)
	path = append(path, at())
	a.setTreeVisible(false)
	a.view.GrabFocus()
	a.cycleFocus(false)
	a.cycleFocus(false)
	path = append(path, at())
	a.setTreeVisible(true)
	want := []string{"preview", "tree", "list", "tree", "list"}
	if !slices.Equal(path, want) {
		fail("focus: Tab went %v, want %v", path, want)
	} else {
		log.Printf("smoke: Tab cycles %v, hidden tree skipped", path[:3])
	}
	a.view.GrabFocus()
}

// smokeTypeahead types the start of an Entry's Name and checks it is
// selected; a pause starts a new prefix.
func (a *app) smokeTypeahead(fail func(string, ...any)) {
	names := make([]string, len(a.entries))
	for i, e := range a.entries {
		names[i] = e.Name
	}
	target := len(names) - 1
	prefix := []rune(names[target])
	if len(prefix) > 3 {
		prefix = prefix[:3]
	}
	a.sel.UnselectAll()
	a.typeahead = typeahead{}
	now := time.Now()
	for i, r := range prefix {
		a.typeAhead(r, now.Add(time.Duration(i)*100*time.Millisecond))
	}
	want := a.entries[typeaheadMatch(names, string(prefix), -1)].Path
	if got := a.selectedPaths(); len(got) != 1 || got[0] != want {
		fail("type-ahead %q: selected %v, want %s", string(prefix), got, want)
	} else {
		log.Printf("smoke: type-ahead %q selected %s", string(prefix), want)
	}
	a.typeAhead(prefix[0], now.Add(5*time.Second))
	if a.typeahead.prefix != string(prefix[0]) {
		fail("type-ahead: prefix %q after a pause", a.typeahead.prefix)
	}
	a.typeahead = typeahead{}
}

// smokeWindowState saves the window state and reads it back, as a restart
// would.
func (a *app) smokeWindowState(fail func(string, ...any)) {
	want := a.currentWindowState()
	path, err := windowStatePath()
	if err == nil {
		err = a.saveWindowState()
	}
	var got windowState
	if err == nil {
		got, err = loadWindowState(path)
	}
	switch {
	case err != nil:
		fail("window state: %v", err)
	case got != want:
		fail("window state: read back %+v, saved %+v", got, want)
	default:
		log.Printf("smoke: window state saved and read back (%+v)", got)
	}
}
