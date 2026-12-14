package gtkui

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// smokeOps checks the file operations (ticket 25) in a throwaway Folder
// made with os.MkdirTemp, so under $TMPDIR. It never touches the start
// Folder. Steps: the context menu on empty space and on rows (selection
// and enabled actions), New Folder and New File through the name popover,
// an invalid name as a status message, Rename (stem preselected), Copy and
// Cut then Paste into the child Folder, Ctrl+A, Open, and Delete. When the
// Folder cannot be trashed (tmpfs) Delete brings up the permanent-delete
// confirmation, which is cancelled once and then accepted. When it can be
// trashed the Delete step is skipped, so nothing lands in the user's trash.
func (a *app) smokeOps(fail func(string, ...any), done func()) {
	start := a.explorer.CurrentFolder()
	dir, err := os.MkdirTemp("", "gotk4-smoke-ops-")
	if err != nil {
		fail("ops: %v", err)
		done()
		return
	}
	finished := false
	finish := func() {
		if finished {
			return
		}
		finished = true
		a.afterShow = func() {
			os.RemoveAll(dir)
			done()
		}
		a.navigateTo(start)
	}
	// A step whose operation never ends must not hang the smoke run.
	glib.TimeoutAdd(30000, func() bool {
		if !finished {
			fail("ops: timed out")
			a.ops.afterOp = nil
			finish()
		}
		return false
	})
	for _, name := range []string{"x.txt", "y.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
			fail("ops: %v", err)
		}
	}
	in := func(names ...string) string { return filepath.Join(append([]string{dir}, names...)...) }
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	ctrl := gdk.ControlMask

	var steps []func()
	trashable := false
	next := func() {
		if !strings.HasPrefix(a.explorer.CurrentFolder(), dir) {
			fail("ops: left the throwaway Folder (at %s); stopping", a.explorer.CurrentFolder())
			steps = nil
			finish()
			return
		}
		step := steps[0]
		steps = steps[1:]
		step()
	}
	// key presses a shortcut and continues after the operation it starts.
	afterOp := func(check func()) { a.ops.afterOp = func() { check(); next() } }
	key := func(keyval uint, state gdk.ModifierType) {
		if !a.onKey(keyval, state) {
			fail("ops: key %s not handled", gdk.KeyvalName(keyval))
		}
	}
	// prompt waits for the name popover, checks its text and selection,
	// then commits name.
	prompt := func(step, wantText string, wantSel int, name string) {
		poll(2000, func() bool { return a.ops.prompt != nil && a.ops.prompt.pop.Visible() }, func(ok bool) {
			if !ok {
				fail("%s: name popover did not open", step)
				finish()
				return
			}
			e := a.ops.prompt.entry
			selEnd := func() int { _, end, _ := e.SelectionBounds(); return end }
			poll(1000, func() bool { return wantSel < 0 || selEnd() == wantSel }, func(bool) {
				switch {
				case e.Text() != wantText:
					fail("%s: popover text %q, want %q", step, e.Text(), wantText)
				case wantSel >= 0 && selEnd() != wantSel && !e.HasFocus():
					// Without real input the compositor gives the popover no
					// keyboard focus, and GtkText then keeps no selection.
					log.Printf("smoke: %s: stem selection not checked (popover has no keyboard focus)", step)
				case wantSel >= 0 && selEnd() != wantSel:
					fail("%s: selection ends at %d, want %d", step, selEnd(), wantSel)
				}
				e.SetText(name)
				e.Emit("activate") // as Enter
			})
		})
	}
	// pasteKey presses Ctrl+V. The compositor may drop the clipboard of an
	// unfocused window (Paste then greys out); the copied Files are then
	// pasted through the same path Ctrl+V takes after reading the clipboard.
	pasteKey := func(cut bool, paths ...string) {
		if a.actionEnabled("paste") {
			key(gdk.KEY_v, ctrl)
			return
		}
		log.Printf("smoke: clipboard not kept by the compositor (no input serial); pasting the copied URIs directly")
		uris := make([]string, len(paths))
		for i, p := range paths {
			uris[i] = a.fs.URI(p)
		}
		a.pasteURIs(cut, uris)
	}
	checkSelected := func(step string, want ...string) {
		if got := a.selectedPaths(); !slices.Equal(got, want) {
			fail("%s: selection %v, want %v", step, got, want)
		}
	}
	enabled := func(step string, want map[string]bool) {
		for name, on := range want {
			if a.actionEnabled(name) != on {
				fail("%s: action %s enabled=%v", step, name, !on)
			}
		}
	}
	rowPoint := func(p string) (float64, float64, bool) {
		for _, c := range a.cells {
			if c.path == p && c.field == core.NameField && gtk.BaseWidget(c.root).Mapped() {
				return gtk.BaseWidget(c.root).TranslateCoordinates(a.view, 4, 4)
			}
		}
		return 0, 0, false
	}

	steps = append(steps, func() {
		// Context menu on empty space below the rows.
		a.selectPaths(in("x.txt"))
		a.openContextMenu(20, float64(a.view.Height()-6))
		checkSelected("menu on empty space")
		enabled("menu on empty space", map[string]bool{"open": false, "rename": false, "copy": false, "cut": false, "trash": false, "new-folder": true, "new-file": true})
		if !a.ops.menu.Visible() {
			fail("context menu did not open")
		}
		a.ops.menu.Popdown()
		// On a row: it selects that row.
		x, y, ok := rowPoint(in("y.txt"))
		if !ok {
			fail("ops: no Name cell for y.txt")
		}
		a.openContextMenu(x, y)
		checkSelected("menu on row", in("y.txt"))
		enabled("menu on row", map[string]bool{"open": true, "rename": true, "copy": true, "trash": true})
		a.ops.menu.Popdown()
		// On a row of a multi-selection: the selection stays.
		a.selectPaths(in("x.txt"), in("y.txt"))
		a.openContextMenu(x, y)
		checkSelected("menu on selected row", in("x.txt"), in("y.txt"))
		enabled("menu on 2 rows", map[string]bool{"rename": false, "copy": true, "cut": true, "trash": true})
		a.ops.menu.Popdown()
		if !a.onKey(gdk.KEY_F2, 0) || a.ops.prompt != nil {
			fail("F2 with 2 selected opened a rename popover")
		}
		log.Printf("smoke: context menu ok (empty space, row, multi-selection)")

		afterOp(func() {
			if !exists(in("sub")) {
				fail("new Folder: sub missing")
			}
			checkSelected("new Folder", in("sub"))
			log.Printf("smoke: New Folder ok (%q)", a.message.Text())
		})
		key(gdk.KEY_N, ctrl|gdk.ShiftMask)
		prompt("new Folder", "", -1, "sub")
	}, func() {
		afterOp(func() {
			if !exists(in("n.txt")) {
				fail("new File: n.txt missing")
			}
			checkSelected("new File", in("n.txt"))
			log.Printf("smoke: New File ok")
		})
		a.activateAction("new-file") // as the menu item
		prompt("new File", "", -1, "n.txt")
	}, func() {
		afterOp(func() {
			if !strings.Contains(a.message.Text(), "invalid") || exists(in("a")) {
				fail("invalid name: status %q", a.message.Text())
			} else {
				log.Printf("smoke: invalid name reported (%q)", a.message.Text())
			}
		})
		a.activateAction("new-folder")
		prompt("invalid name", "", -1, "a/b")
	}, func() {
		afterOp(func() {
			if !exists(in("z.txt")) || exists(in("x.txt")) {
				fail("rename: z.txt=%v x.txt=%v", exists(in("z.txt")), exists(in("x.txt")))
			}
			checkSelected("rename", in("z.txt"))
			log.Printf("smoke: Rename ok")
		})
		a.selectPaths(in("x.txt"))
		key(gdk.KEY_F2, 0)
		prompt("rename", "x.txt", 1, "z.txt")
	}, func() {
		// Copy z.txt, open sub, paste.
		a.selectPaths(in("z.txt"))
		key(gdk.KEY_c, ctrl)
		a.afterShow = func() {
			// The empty Folder's list keeps the focus (ticket 45).
			if !a.listHasFocus() {
				fail("empty Folder: focus left the list view")
			} else {
				log.Printf("smoke: empty Folder keeps the focus in the list view")
			}
			afterOp(func() {
				if !exists(in("sub", "z.txt")) || !exists(in("z.txt")) {
					fail("copy-paste: sub/z.txt=%v z.txt=%v", exists(in("sub", "z.txt")), exists(in("z.txt")))
				}
				checkSelected("copy-paste", in("sub", "z.txt"))
				log.Printf("smoke: Copy + Paste ok")
			})
			pasteKey(false, in("z.txt"))
		}
		a.view.GrabFocus()
		a.navigateTo(in("sub"))
	}, func() {
		a.afterShow = func() {
			a.selectPaths(in("y.txt"))
			key(gdk.KEY_x, ctrl)
			a.afterShow = func() {
				afterOp(func() {
					if !exists(in("sub", "y.txt")) || exists(in("y.txt")) {
						fail("cut-paste: sub/y.txt=%v y.txt=%v", exists(in("sub", "y.txt")), exists(in("y.txt")))
					}
					checkSelected("cut-paste", in("sub", "y.txt"))
					log.Printf("smoke: Cut + Paste ok")
				})
				pasteKey(true, in("y.txt"))
			}
			a.navigateTo(in("sub"))
		}
		a.goUp()
	}, func() {
		a.afterShow = func() {
			key(gdk.KEY_a, ctrl)
			if n := len(a.selectedPaths()); n != int(a.model.NItems()) || n != 3 {
				fail("Ctrl+A: %d of %d selected", n, a.model.NItems())
			}
			trashable, _ = a.fs.TrashAvailable(context.Background(), in("z.txt"))
			if trashable {
				log.Printf("smoke: Delete skipped (%s can be trashed; run with TMPDIR on tmpfs to check the confirmation)", dir)
				next()
				return
			}
			a.selectPaths(in("n.txt"), in("z.txt"))
			afterOp(func() {
				if !exists(in("n.txt")) || !exists(in("z.txt")) || a.message.Text() != "deletion cancelled" {
					fail("cancelled delete: n=%v z=%v status %q", exists(in("n.txt")), exists(in("z.txt")), a.message.Text())
				} else {
					log.Printf("smoke: permanent delete cancelled, nothing deleted")
				}
			})
			a.withConfirmation(fail, false)
			key(gdk.KEY_Delete, 0)
		}
		a.goUp()
	}, func() {
		if trashable {
			next()
			return
		}
		a.selectPaths(in("n.txt"), in("z.txt"))
		afterOp(func() {
			if exists(in("n.txt")) || exists(in("z.txt")) {
				fail("confirmed delete: n=%v z=%v", exists(in("n.txt")), exists(in("z.txt")))
			}
			checkSelected("after delete", in("sub"))
			log.Printf("smoke: permanent delete confirmed, selection moved to sub")
		})
		a.withConfirmation(fail, true)
		key(gdk.KEY_Delete, 0)
	}, func() {
		// Open on a selected Folder navigates into it.
		a.selectPaths(in("sub"))
		a.afterShow = func() {
			if a.explorer.CurrentFolder() != in("sub") {
				fail("Open: at %s", a.explorer.CurrentFolder())
			} else {
				log.Printf("smoke: Open ok")
			}
			finish()
		}
		a.activateAction("open")
	})
	// Start only once the list shows the throwaway Folder and has laid out
	// its rows; every step acts on the selection or the current Folder.
	a.navigateTo(dir)
	poll(5000, func() bool { return a.explorer.CurrentFolder() == dir && a.model.NItems() == 2 }, func(ok bool) {
		if !ok {
			fail("ops: list never showed %s (at %s)", dir, a.explorer.CurrentFolder())
			finish()
			return
		}
		glib.TimeoutAdd(300, func() bool { next(); return false })
	})
}

// withConfirmation answers the next permanent-delete confirmation after
// checking it is a modal dialog showing core's warning.
func (a *app) withConfirmation(fail func(string, ...any), confirm bool) {
	poll(3000, func() bool { return a.ops.confirm != nil && a.ops.confirm.win.Visible() }, func(ok bool) {
		if !ok {
			fail("no permanent-delete confirmation")
			return
		}
		d := a.ops.confirm
		if !d.win.Modal() || !strings.Contains(d.text, "permanent") {
			fail("confirmation: modal=%v text %q", d.win.Modal(), d.text)
		}
		if confirm {
			d.ok.Emit("clicked")
		} else {
			d.cancel.Emit("clicked")
		}
	})
}
