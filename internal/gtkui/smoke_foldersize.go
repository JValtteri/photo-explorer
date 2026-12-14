package gtkui

import (
	"log"
	"os"
	"path/filepath"

	"github.com/diamondburned/gotk4/pkg/glib/v2"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// smokeChildSizes checks tickets 46 and 49 in a throwaway Folder made with
// os.MkdirTemp: a child Folder's Size cell shows its measured size once
// core has streamed it in, and the status bar total includes it.
func (a *app) smokeChildSizes(fail func(string, ...any), done func()) {
	start := a.explorer.CurrentFolder()
	dir, err := os.MkdirTemp("", "gotk4-smoke-sizes-")
	if err != nil {
		fail("child sizes: %v", err)
		done()
		return
	}
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(filepath.Join(sub, "deep"), 0o755); err != nil {
		fail("child sizes: %v", err)
	}
	for name, size := range map[string]int{"sub/a.bin": 2000, "sub/deep/b.bin": 1000, "top.txt": 10} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0o644); err != nil {
			fail("child sizes: %v", err)
		}
	}
	finish := func() {
		a.afterShow = func() {
			os.RemoveAll(dir)
			done()
		}
		a.navigateTo(start)
	}
	sizeCell := func() string {
		for _, c := range a.cells {
			if c.path == sub && c.field == core.SizeField {
				return c.label.Text()
			}
		}
		return ""
	}
	const want = "2.9 KiB"
	const wantTotal = "2 Entries, 2.9 KiB"
	a.afterShow = func() {
		tries := 0
		glib.TimeoutAdd(50, func() bool {
			text, summary := sizeCell(), a.summary.Text()
			// Ticket 49: the total is the child's size plus top.txt.
			if text == want && summary == wantTotal {
				log.Printf("smoke: child Folder size in the Size column ok (%q, total %q)", text, summary)
				finish()
				return false
			}
			if tries++; tries > 100 {
				fail("child sizes: Size cell of %s = %q, want %q; status %q, want %q", sub, text, want, summary, wantTotal)
				finish()
				return false
			}
			return true
		})
	}
	a.navigateTo(dir)
}
