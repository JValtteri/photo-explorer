package gtkui

import (
	"context"
	"log"
	"slices"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// storedFields reads a profile's fields back from the configuration, as a
// restart would.
func (a *app) storedFields(p fieldProfile) []core.MetadataField {
	if p.preview {
		return storedPreview().Fields(p.photo())
	}
	e, err := core.NewExplorer(context.Background(), a.fs, core.WithConfiguration(config.NewXDG()))
	if err != nil {
		return nil
	}
	return e.Profile(p.folder).Fields
}

// shownPreviewFields is the field names the preview panel shows.
func (a *app) shownPreviewFields() []core.MetadataField {
	var names []core.MetadataField
	for row := 0; ; row++ {
		l, ok := a.pv.fields.ChildAt(0, row).(*gtk.Label)
		if !ok {
			return names
		}
		names = append(names, core.MetadataField(l.Text()))
	}
}

// smokePrefs checks the preferences window: Ctrl+, opens it non-modal, and
// on each of the four pages showing, moving and hiding a field and
// "Restore defaults" change core, the configuration file and the open
// window (columns or preview fields) at once. The child Folder sizes switch
// turns the Size of the shown child Folders off and on. The menu action
// reopens it.
func (a *app) smokePrefs(fail func(string, ...any), done func()) {
	steps := []func(){}
	next := func() {
		if len(steps) == 0 {
			done()
			return
		}
		step := steps[0]
		steps = steps[1:]
		glib.TimeoutAdd(150, func() bool { step(); return false })
	}

	// A single Entry in the preview, so preview edits have fields to show.
	a.selectPaths(a.model.String(0))
	selected := a.byPath[a.model.String(0)]
	previewPhoto := a.photoFolderFor(selected)

	a.onKey(gdk.KEY_comma, gdk.ControlMask) // as Ctrl+,
	ui := &a.prefs
	switch {
	case ui.win == nil || !ui.win.Visible():
		fail("prefs: Ctrl+, did not open the window")
		done()
		return
	case ui.win.Modal() || !a.win.Sensitive():
		fail("prefs: modal=%v main sensitive=%v", ui.win.Modal(), a.win.Sensitive())
	case ui.notebook.NPages() != len(fieldProfiles):
		fail("prefs: %d pages", ui.notebook.NPages())
	case fieldProfiles[ui.notebook.CurrentPage()] != columnProfile(a.shownProfile):
		fail("prefs: opened on page %d, view shows %s", ui.notebook.CurrentPage(), a.shownProfile)
	default:
		log.Printf("smoke: prefs window open, non-modal (page %s)", fieldProfiles[ui.notebook.CurrentPage()].title())
	}

	var checkNow func(int, string, []core.MetadataField, func())
	// check verifies core, the stored configuration and the window after
	// an edit of page i.
	check := func(i int, step string, want []core.MetadataField, then func()) {
		glib.TimeoutAdd(100, func() bool { checkNow(i, step, want, then); return false })
	}
	checkNow = func(i int, step string, want []core.MetadataField, then func()) {
		p := fieldProfiles[i]
		name := p.title() + " " + step
		if got := a.profileFields(p); !slices.Equal(got, want) {
			fail("prefs %s: core %v, want %v", name, got, want)
		}
		if got := a.storedFields(p); !slices.Equal(got, want) {
			fail("prefs %s: stored %v, want %v", name, got, want)
		}
		if got := ui.restore[i].Sensitive(); got == slices.Equal(want, p.defaults()) {
			fail("prefs %s: Restore defaults sensitive=%v", name, got)
		}
		switch {
		case !p.preview && p.folder == a.shownProfile:
			a.checkColumns(fail, "prefs "+name)
			then()
		case p.preview && p.photo() == previewPhoto:
			poll(10000, func() bool { return slices.Equal(a.shownPreviewFields(), want) }, func(ok bool) {
				if !ok {
					fail("prefs %s: preview shows %v, want %v", name, a.shownPreviewFields(), want)
				} else {
					log.Printf("smoke: prefs %s ok, preview shows %v", name, want)
				}
				then()
			})
		default:
			if !slices.Equal(a.shownFields, a.explorer.VisibleFields()) {
				fail("prefs %s: other profile changed the columns", name)
			}
			log.Printf("smoke: prefs %s ok (%v)", name, want)
			then()
		}
	}

	for i, p := range fieldProfiles {
		var before []core.MetadataField
		var added core.MetadataField
		steps = append(steps, func() {
			ui.notebook.SetCurrentPage(i)
			before = a.profileFields(p)
			for _, f := range core.AllMetadataFields {
				if !slices.Contains(before, f) {
					added = f
					break
				}
			}
			ui.rows[i][added].check.SetActive(true) // as a click on the check
			check(i, "show "+string(added), append(slices.Clone(before), added), next)
		}, func() {
			ui.rows[i][added].up.Emit("clicked")
			want := slices.Clone(before)
			want = slices.Insert(want, len(want)-1, added)
			check(i, "move "+string(added), want, next)
		}, func() {
			ui.rows[i][added].check.SetActive(false)
			check(i, "hide "+string(added), before, next)
		}, func() {
			// Leave the profile off its defaults, then restore them.
			ui.rows[i][before[0]].down.Emit("clicked")
			ui.rows[i][added].check.SetActive(true)
			next()
		}, func() {
			ui.restore[i].Emit("clicked")
			check(i, "restore defaults", p.defaults(), next)
		})
	}

	steps = append(steps, func() {
		a.sel.UnselectAll()
		a.smokeChildSizesSwitch(fail, false, next)
	}, func() {
		a.smokeChildSizesSwitch(fail, true, next)
	}, func() {
		ui.win.Close()
		if ui.win.Visible() {
			fail("prefs: still visible after close")
		}
		a.mainMenu.ActivateAction("win.preferences", nil) // as the menu item
		if !ui.win.Visible() {
			fail("prefs: menu action did not reopen the window")
		} else {
			log.Printf("smoke: prefs close and reopen from the menu ok")
		}
		ui.win.Close()
		a.sel.UnselectAll()
		next()
	})
	next()
}

// smokeChildSizesSwitch flips the child Folder sizes switch as a click
// would, and checks core, the stored configuration, the shown child
// Folders' Size and the status bar: off, every child Folder has a blank
// Size; on, each is calculating or measured.
func (a *app) smokeChildSizesSwitch(fail func(string, ...any), on bool, done func()) {
	name := map[bool]string{false: "off", true: "on"}[on]
	a.prefs.childSizes.SetActive(on)
	if got := a.explorer.ChildFolderSizes(); got != on {
		fail("prefs folder sizes %s: core %v", name, got)
	}
	if stored, err := config.NewXDG().Load(context.Background()); err != nil || stored.SkipChildFolderSizes == on {
		fail("prefs folder sizes %s: stored %+v, %v", name, stored.SkipChildFolderSizes, err)
	}
	var folders []string
	for p, e := range a.byPath {
		if e.Kind == core.FolderKind && e.Metadata.FolderSize != core.FolderSizeLink {
			folders = append(folders, p)
		}
	}
	shown := func() bool {
		for _, p := range folders {
			e, ok := a.byPath[p]
			if !ok || (e.Metadata.FieldText(core.SizeField) == "") == on {
				return false
			}
		}
		for _, c := range a.cells {
			if c.field == core.SizeField && slices.Contains(folders, c.path) && (c.label.Text() == "") == on {
				return false
			}
		}
		// Off, a Folder with child Folders has no total, only a count.
		if !on && len(folders) > 0 && strings.Contains(a.summary.Text(), ", ") {
			return false
		}
		return a.summary.Text() == a.explorer.StatusSummary().Text
	}
	poll(5000, shown, func(ok bool) {
		if !ok {
			fail("prefs folder sizes %s: child Folders %v or status %q not updated", name, folders, a.summary.Text())
		} else {
			log.Printf("smoke: prefs folder sizes %s ok (%d child Folders, status %q)", name, len(folders), a.summary.Text())
		}
		done()
	})
}
