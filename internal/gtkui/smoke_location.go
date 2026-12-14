package gtkui

import (
	"log"
	"os"
	"path/filepath"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// smokeLocationTab checks ticket 42: Tab in the location field completes a
// Folder name (unique match adds "/", several stop at the common prefix,
// hidden Folders only after "."), lists the candidates on a second Tab, and
// keeps the focus in the field. The Folders are made under os.MkdirTemp.
func (a *app) smokeLocationTab(fail func(string, ...any), done func()) {
	dir, err := os.MkdirTemp("", "gotk4-smoke-tab-")
	if err != nil {
		fail("location Tab: %v", err)
		done()
		return
	}
	for _, name := range []string{"alpha1", "alpha2", "beta", ".hidden"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			fail("location Tab: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "betafile"), nil, 0o644); err != nil {
		fail("location Tab: %v", err)
	}
	a.editLocation()
	if a.cycleFocus(false) {
		fail("location Tab: the pane keys took Tab from the location field")
	}
	steps := []struct{ typed, want, status string }{
		{dir + "/b", dir + "/beta/", ""},
		{dir + "/al", dir + "/alpha", ""},
		{dir + "/alpha", dir + "/alpha", "alpha1 alpha2"},
		{dir + "/", dir + "/", "alpha1 alpha2 beta"},
		{dir + "/.h", dir + "/.hidden/", ""},
	}
	var step func(i int)
	step = func(i int) {
		if i == len(steps) {
			a.showCrumbs()
			os.RemoveAll(dir)
			log.Printf("smoke: location Tab completion ok")
			done()
			return
		}
		s := steps[i]
		a.locEntry.SetText(s.typed)
		a.showMessage("")
		if !a.locationKey(gdk.KEY_Tab, 0) {
			fail("location Tab: Tab not handled")
		}
		a.completeLocationEntry(func() {
			switch {
			case a.locEntry.Text() != s.want:
				fail("location Tab: %q completed to %q, want %q", s.typed, a.locEntry.Text(), s.want)
			case s.status != "" && a.message.Text() != s.status:
				fail("location Tab: %q lists %q, want %q", s.typed, a.message.Text(), s.status)
			case a.locStack.VisibleChildName() != "entry" || a.locEntry.StateFlags()&gtk.StateFlagFocusWithin == 0:
				fail("location Tab: %q moved the focus out of the field", s.typed)
			}
			step(i + 1)
		})
	}
	step(0)
}
