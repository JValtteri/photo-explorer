package gtkui

import (
	"strings"
	"time"
	"unicode"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// Keyboard focus (ticket 27): Tab and Shift+Tab cycle tree → list →
// preview, skipping a hidden pane, and typing in the list jumps to the
// first Entry whose Name starts with what was typed.

// typeaheadReset is how long a pause starts a new type-ahead prefix.
const typeaheadReset = time.Second

type typeahead struct {
	prefix string
	last   time.Time
}

// paneKeys runs in the capture phase so Tab leaves a list or the tree
// before the list moves focus between its own rows and cells.
func (a *app) paneKeys() *gtk.EventControllerKey {
	keys := gtk.NewEventControllerKey()
	keys.SetPropagationPhase(gtk.PhaseCapture)
	keys.ConnectKeyPressed(func(keyval, _ uint, state gdk.ModifierType) bool {
		if state&(gdk.ControlMask|gdk.AltMask) != 0 {
			return false
		}
		switch keyval {
		case gdk.KEY_Tab:
			return a.cycleFocus(state&gdk.ShiftMask != 0)
		case gdk.KEY_ISO_Left_Tab:
			return a.cycleFocus(true)
		}
		return false
	})
	return keys
}

// pane is one Tab stop of the main window.
type pane struct {
	area  gtk.Widgetter
	shown func() bool
	focus func() bool
}

func (a *app) panes() []pane {
	return []pane{
		{a.treeScroll, a.treeScroll.Visible, a.treeView.GrabFocus},
		{a.scroll, func() bool { return true }, a.view.GrabFocus},
		{a.pv.box, a.pv.box.Visible, a.focusPreviewPane},
	}
}

// focusPreviewPane focuses Develop RAW when it can be clicked, otherwise
// the panel itself (it is focusable so the focus has somewhere to go).
func (a *app) focusPreviewPane() bool {
	if a.pv.develop.Sensitive() && a.pv.develop.GrabFocus() {
		return true
	}
	return a.pv.box.GrabFocus()
}

// currentPane is the index of the pane holding the keyboard focus, or -1
// when it is elsewhere (toolbar, location field, a popover).
func (a *app) currentPane() int {
	focus := a.win.Focus()
	if focus == nil {
		return -1
	}
	w := gtk.BaseWidget(focus)
	// A popover (context menu, name field) is parented to the list but is a
	// surface of its own; Tab there is the popover's.
	if native := w.Native(); native == nil || widgetID(native) != widgetID(a.win) {
		return -1
	}
	for i, p := range a.panes() {
		if widgetID(focus) == widgetID(p.area) || w.IsAncestor(p.area) {
			return i
		}
	}
	return -1
}

// cycleFocus moves the focus to the next shown pane, or the previous one
// with back. It reports false, leaving Tab to GTK, outside the panes.
func (a *app) cycleFocus(back bool) bool {
	cur := a.currentPane()
	if cur < 0 {
		return false
	}
	panes := a.panes()
	step := 1
	if back {
		step = len(panes) - 1
	}
	for i := (cur + step) % len(panes); i != cur; i = (i + step) % len(panes) {
		if panes[i].shown() && panes[i].focus() {
			return true
		}
	}
	return true // the only shown pane keeps the focus
}

// listKeys gives the detail list type-ahead find.
func (a *app) listKeys() *gtk.EventControllerKey {
	keys := gtk.NewEventControllerKey()
	keys.ConnectKeyPressed(func(keyval, _ uint, state gdk.ModifierType) bool {
		if state&(gdk.ControlMask|gdk.AltMask|gdk.SuperMask) != 0 {
			return false
		}
		r := rune(gdk.KeyvalToUnicode(keyval))
		if r == 0 || !unicode.IsPrint(r) {
			return false
		}
		return a.typeAhead(r, time.Now())
	})
	return keys
}

// typeAhead adds r to the prefix and selects the matching Entry. Space
// only counts inside a prefix, so it still toggles selection otherwise.
func (a *app) typeAhead(r rune, now time.Time) bool {
	t := &a.typeahead
	if now.Sub(t.last) > typeaheadReset {
		t.prefix = ""
	}
	if r == ' ' && t.prefix == "" {
		return false
	}
	t.prefix += string(r)
	t.last = now
	names := make([]string, len(a.entries))
	for i, e := range a.entries {
		names[i] = e.Name
	}
	from := -1
	if bits := a.sel.Selection(); bits.Size() > 0 {
		from = int(bits.Minimum())
	}
	i := typeaheadMatch(names, t.prefix, from)
	if i < 0 {
		return true // keep the key: no match is not a reason to act on it
	}
	a.view.ScrollTo(uint(i), nil, gtk.ListScrollFocus|gtk.ListScrollSelect, nil)
	return true
}

// typeaheadMatch finds the Entry for a type-ahead prefix, case-insensitive,
// searching from the current row (from, or -1) and wrapping around. A
// prefix of one repeated letter ("ccc") steps through the Names starting
// with that letter, as in file managers; any other prefix stays on the
// current row while it still matches.
func typeaheadMatch(names []string, prefix string, from int) int {
	if len(names) == 0 || prefix == "" {
		return -1
	}
	prefix = strings.ToLower(prefix)
	start := max(from, 0)
	runes := []rune(prefix)
	if len(runes) > 1 && strings.Count(prefix, string(runes[0])) == len(runes) {
		prefix = string(runes[0])
		start = from + 1
	} else if len(runes) == 1 {
		start = from + 1
	}
	for k := range names {
		i := (start + k) % len(names)
		if strings.HasPrefix(strings.ToLower(names[i]), prefix) {
			return i
		}
	}
	return -1
}
