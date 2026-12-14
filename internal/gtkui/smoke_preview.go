package gtkui

import (
	"context"
	"log"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/adapters/config"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// poll calls then(true) once cond holds, or then(false) after timeout ms.
func poll(timeout int, cond func() bool, then func(bool)) {
	waited := 0
	var tick func() bool
	tick = func() bool {
		if cond() {
			then(true)
			return false
		}
		waited += 50
		if waited >= timeout {
			then(false)
			return false
		}
		return true
	}
	glib.TimeoutAdd(50, tick)
}

// selectPaths replaces the list selection, one row at a time as a user
// would, so each step schedules (and cancels) a preview render.
func (a *app) selectPaths(paths ...string) {
	a.sel.UnselectAll()
	for _, p := range paths {
		for i := uint(0); i < a.model.NItems(); i++ {
			if a.model.String(i) == p {
				a.sel.SelectItem(i, false)
			}
		}
	}
}

// previewWidth is the panel's width as the app stores it.
func (a *app) previewWidth() int { return a.pv.paned.Width() - a.pv.paned.Position() }

// storedPreview reads the preview state back through a fresh panel, as a
// restart would.
func storedPreview() *core.PreviewPanel {
	p := core.NewPreviewPanel(nil, config.NewXDG())
	p.Load(context.Background())
	return p
}

// smokePreview checks the preview panel: stored width applied, a stale
// render dropped, a single Photo's image and fields, Develop RAW, the
// placeholder, a Pile preview with aggregated fields, collapse/restore
// with F11 and the toolbar button, and a dragged width saved through core.
func (a *app) smokePreview(fail func(string, ...any), done func()) {
	pv := &a.pv
	if !pv.box.Visible() || !pv.toggle.Active() || !pv.panel.Open() {
		fail("preview: not open at start (visible=%v toggle=%v core=%v)", pv.box.Visible(), pv.toggle.Active(), pv.panel.Open())
	}
	if w := a.previewWidth(); w != int(pv.panel.Width()) {
		fail("preview: width %d, core %v", w, pv.panel.Width())
	} else {
		log.Printf("smoke: preview open at stored width %d", w)
	}

	var photo, raw, other string
	for _, e := range a.entries {
		switch {
		case e.Name == "portrait.CR2": // test-data: checks EXIF orientation
			raw = e.Path
		case e.Kind == core.FileKind && core.IsRawName(e.Name) && raw == "":
			raw = e.Path
		case e.Kind == core.FileKind && core.IsPhotoName(e.Name) && photo == "":
			photo = e.Path
		case !core.IsPhotoName(e.Name) && other == "":
			other = e.Path
		}
	}
	if raw != "" {
		photo = raw
	}
	shownIs := func(path string) func() bool {
		return func() bool {
			v := pv.shown.view
			return v.Pile == nil && v.Entry.Path == path
		}
	}
	checkFields := func(step string) {
		view := pv.panel.View()
		want := pv.panel.Fields(view.PhotoFolder)
		i := 0
		for child := pv.fields.FirstChild(); child != nil; child = gtk.BaseWidget(child).NextSibling() {
			i++
		}
		if i != 2*len(want) || len(view.Fields) != len(want) {
			fail("%s: %d field widgets, core profile has %d fields", step, i/2, len(want))
			return
		}
		for row, f := range view.Fields {
			name := pv.fields.ChildAt(0, row).(*gtk.Label).Text()
			value := pv.fields.ChildAt(1, row).(*gtk.Label).Text()
			if name != string(f.Name) || value != f.Text || f.Name != want[row] {
				fail("%s: field row %d shows %s=%q, core %s=%q", step, row, name, value, f.Name, f.Text)
			}
		}
	}

	steps := []func(){}
	next := func() {
		if len(steps) == 0 {
			done()
			return
		}
		step := steps[0]
		steps = steps[1:]
		step()
	}

	if photo != "" {
		steps = append(steps, func() {
			// Select another Entry, then the Photo straight away: only the
			// Photo's render may show.
			first := a.entries[0].Path
			if first == photo {
				first = a.entries[len(a.entries)-1].Path
			}
			a.selectPaths(first)
			a.selectPaths(photo)
			poll(15000, shownIs(photo), func(ok bool) {
				glib.TimeoutAdd(300, func() bool { // let a stale result arrive, if any
					tex := pv.shown.image
					switch {
					case !ok || pv.shown.view.Entry.Path != photo:
						fail("preview: shows %q, want %q", pv.shown.view.Entry.Path, photo)
					case tex == nil || pv.stack.VisibleChildName() != "image" || pv.picture.Paintable() == nil:
						fail("preview: %s has no image (stack %s, status %q)", photo, pv.stack.VisibleChildName(), pv.shown.view.Status)
					case pv.develop.Sensitive() != core.IsRawName(photo):
						fail("preview: Develop RAW sensitive=%v for %s", pv.develop.Sensitive(), photo)
					default:
						log.Printf("smoke: preview image ok (%s, %dx%d, stale render dropped)", photo, tex.Width(), tex.Height())
					}
					if pv.shown.view.Entry.Name == "portrait.CR2" && tex != nil && tex.Height() <= tex.Width() {
						fail("preview: portrait.CR2 is not upright (%dx%d)", tex.Width(), tex.Height())
					}
					checkFields("single Photo fields")
					next()
					return false
				})
			})
		})
	} else {
		log.Printf("smoke: preview image skipped (no Photo in Folder)")
	}

	if raw != "" {
		steps = append(steps, func() {
			before := pv.shows
			pv.develop.Emit("clicked")
			poll(60000, func() bool { return pv.shows > before }, func(ok bool) {
				view := pv.shown.view
				switch {
				case !ok:
					fail("develop: no result within 60 s")
				case view.Mode == core.PreviewDeveloped && pv.shown.image != nil && !pv.develop.Sensitive():
					log.Printf("smoke: Develop RAW ok (%dx%d)", pv.shown.image.Width(), pv.shown.image.Height())
				case view.Mode == core.PreviewEmbedded && view.Status != "" && pv.stack.VisibleChildName() == "image":
					log.Printf("smoke: Develop RAW failed as allowed, embedded preview kept (%q)", view.Status)
				default:
					fail("develop: mode %v image=%v status %q", view.Mode, pv.shown.image != nil, view.Status)
				}
				next()
			})
		})
	}

	if other != "" {
		steps = append(steps, func() {
			a.selectPaths(other)
			poll(15000, shownIs(other), func(ok bool) {
				want := "placeholder"
				if pv.shown.image != nil {
					want = "image"
				}
				switch {
				case !ok:
					fail("preview: %s never shown", other)
				case pv.stack.VisibleChildName() != want:
					fail("preview: %s shows %s, want %s", other, pv.stack.VisibleChildName(), want)
				case pv.develop.Sensitive():
					fail("preview: Develop RAW sensitive for %s", other)
				default:
					log.Printf("smoke: preview of non-Photo ok (%s: %s)", other, want)
				}
				next()
			})
		})
	}

	steps = append(steps, func() {
		all := make([]string, len(a.entries))
		for i, e := range a.entries {
			all[i] = e.Path
		}
		a.selectPaths(all...)
		poll(15000, func() bool { return pv.shown.view.Pile != nil && len(pv.shown.view.Pile.Tiles) == len(all) }, func(ok bool) {
			if !ok {
				fail("pile: not shown for %d Entries", len(all))
				next()
				return
			}
			decoded, children, multiple := 0, 0, 0
			for _, t := range pv.shown.tiles {
				if t != nil {
					decoded++
				}
			}
			for child := pv.pile.FirstChild(); child != nil; child = gtk.BaseWidget(child).NextSibling() {
				children++
			}
			for _, f := range pv.shown.view.Fields {
				if f.Text == core.MultipleSelectedText {
					multiple++
				}
			}
			switch {
			case pv.stack.VisibleChildName() != "pile" || children != len(all):
				fail("pile: stack %s, %d tiles for %d Entries", pv.stack.VisibleChildName(), children, len(all))
			case decoded > 3 || (photo != "" && decoded == 0):
				fail("pile: %d decoded tiles", decoded)
			case pv.develop.Sensitive():
				fail("pile: Develop RAW sensitive")
			default:
				log.Printf("smoke: pile ok (%d tiles, %d decoded, %d fields \"multiple selected\")", children, decoded, multiple)
			}
			checkFields("pile fields")
			next()
		})
	})

	steps = append(steps, func() {
		width := a.previewWidth()
		pv.toggle.SetActive(false) // as a click on the toolbar button
		stored := storedPreview()
		if pv.box.Visible() || pv.panel.Open() || stored.Open() || pv.panel.View().Pile != nil || pv.stack.VisibleChildName() != "placeholder" {
			fail("collapse: visible=%v core=%v stored=%v", pv.box.Visible(), pv.panel.Open(), stored.Open())
		}
		a.setPreviewOpen(!pv.box.Visible()) // as F11
		glib.TimeoutAdd(300, func() bool {
			switch {
			case !pv.box.Visible() || !pv.toggle.Active() || !storedPreview().Open():
				fail("restore: visible=%v toggle=%v stored=%v", pv.box.Visible(), pv.toggle.Active(), storedPreview().Open())
			case a.previewWidth() != width:
				fail("restore: width %d, want %d", a.previewWidth(), width)
			default:
				log.Printf("smoke: preview collapse/restore ok (width %d)", width)
			}
			next()
			return false
		})
	})

	steps = append(steps, func() {
		pv.paned.SetPosition(pv.paned.Width() - 400) // as a divider drag
		glib.TimeoutAdd(widthSaveDelay+300, func() bool {
			if w := storedPreview().Width(); pv.panel.Width() != 400 || w != 400 {
				fail("preview width: core %v, stored %v, want 400", pv.panel.Width(), w)
			} else {
				log.Printf("smoke: preview width saved (400)")
			}
			a.sel.UnselectAll()
			next()
			return false
		})
	})
	next()
}
