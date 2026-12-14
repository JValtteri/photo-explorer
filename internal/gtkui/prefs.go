package gtkui

import (
	"slices"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// Preferences window (ticket 26): one page per field profile, each with the
// field editor from columns.go and a "Restore defaults" button, under the
// child Folder sizes switch (ticket 48). The window is non-modal and edits
// apply at once, so there is no OK or Apply.

// fieldProfile is one of the four field profiles: the detail-view columns
// (Explorer) or the preview fields (PreviewPanel) of a Folder kind.
type fieldProfile struct {
	folder  core.FolderProfile
	preview bool
}

// fieldProfiles is the order of the preferences window's pages.
var fieldProfiles = []fieldProfile{
	{core.PhotoFolderProfile, false},
	{core.RegularFolderProfile, false},
	{core.PhotoFolderProfile, true},
	{core.RegularFolderProfile, true},
}

func columnProfile(folder core.FolderProfile) fieldProfile { return fieldProfile{folder, false} }

func (p fieldProfile) photo() bool { return p.folder == core.PhotoFolderProfile }

func (p fieldProfile) title() string {
	if p.preview {
		return string(p.folder) + " preview"
	}
	return string(p.folder) + " columns"
}

// defaults are the spec's default fields of the profile.
func (p fieldProfile) defaults() []core.MetadataField {
	switch {
	case p.preview && p.photo():
		return core.DefaultPreviewPhotoFields
	case p.preview:
		return core.DefaultPreviewRegularFields
	case p.photo():
		return core.DefaultPhotoFolderFields
	}
	return core.DefaultRegularFolderFields
}

func (a *app) profileFields(p fieldProfile) []core.MetadataField {
	if p.preview {
		return a.pv.panel.Fields(p.photo())
	}
	return a.explorer.Profile(p.folder).Fields
}

func (a *app) setProfileFields(p fieldProfile, fields []core.MetadataField) error {
	if p.preview {
		return a.pv.panel.SetFields(a.ctx, p.photo(), fields)
	}
	return a.explorer.SetProfileFields(a.ctx, p.folder, fields)
}

func (a *app) moveProfileField(p fieldProfile, field core.MetadataField, delta int) error {
	if p.preview {
		return a.pv.panel.MoveField(a.ctx, p.photo(), field, delta)
	}
	return a.explorer.MoveProfileField(a.ctx, p.folder, field, delta)
}

// fieldsEdited applies a profile edit to the window: the columns or the
// preview fields, then the open editors once the clicked widget's signal
// handler has returned (refilling destroys it).
func (a *app) fieldsEdited(p fieldProfile, err error) {
	if err != nil {
		a.setStatus(p.title() + ": " + err.Error())
	}
	if p.preview {
		a.refreshPreviewFields()
	} else {
		a.syncColumns()
	}
	glib.IdleAdd(func() {
		if a.chooser != nil {
			a.fillChooser()
		}
		a.fillPrefs()
	})
}

// refreshPreviewFields shows the new field list. For a single Entry the
// fields are rebuilt from its Metadata without a new render, so a developed
// RAW stays developed and nothing is decoded again; core has no fields-only
// refresh, and its View keeps the old list until the next focus. A Pile is
// focused again (core aggregates its fields with the render).
func (a *app) refreshPreviewFields() {
	pv := &a.pv
	if !pv.box.Visible() {
		return
	}
	view := pv.panel.View()
	if view.Pile == nil && view.Entry.Path != "" {
		entry := view.Entry
		if e, ok := a.byPath[entry.Path]; ok {
			entry = e // carries Photo metadata streamed in since the render
		}
		a.renderFields(previewFields(entry, pv.panel.Fields(view.PhotoFolder)))
		return
	}
	a.focusPreview()
}

// previewFields builds a single Entry's preview fields as core does.
func previewFields(e core.Entry, fields []core.MetadataField) []core.PreviewField {
	out := make([]core.PreviewField, 0, len(fields))
	for _, f := range fields {
		out = append(out, core.PreviewField{Name: f, Text: e.Metadata.FieldText(f)})
	}
	return out
}

type prefsUI struct {
	win      *gtk.Window
	notebook *gtk.Notebook
	pages    []*gtk.ScrolledWindow // by fieldProfiles index
	restore  []*gtk.Button
	rows     []map[core.MetadataField]fieldRow
	// childSizes turns measuring child Folder sizes on and off.
	childSizes *gtk.Switch
}

// openPreferences shows the preferences window (menu button, Ctrl+,). It
// is built once and hidden on close, so it reopens on the page last used.
func (a *app) openPreferences() {
	if a.prefs.win == nil {
		a.buildPrefs()
	}
	a.fillPrefs()
	a.prefs.win.Present()
}

func (a *app) buildPrefs() {
	ui := &a.prefs
	ui.win = gtk.NewWindow()
	ui.win.SetTitle("Preferences — Photo Explorer")
	ui.win.SetTransientFor(&a.win.Window)
	ui.win.SetModal(false)
	ui.win.SetDestroyWithParent(true)
	ui.win.SetHideOnClose(true)
	ui.win.SetDefaultSize(420, 560)
	esc := gtk.NewEventControllerKey()
	esc.ConnectKeyPressed(func(keyval, _ uint, _ gdk.ModifierType) bool {
		if keyval == gdk.KEY_Escape {
			ui.win.Close()
			return true
		}
		return false
	})
	ui.win.AddController(esc)

	ui.notebook = gtk.NewNotebook()
	ui.notebook.SetScrollable(true)
	ui.pages = make([]*gtk.ScrolledWindow, len(fieldProfiles))
	ui.restore = make([]*gtk.Button, len(fieldProfiles))
	ui.rows = make([]map[core.MetadataField]fieldRow, len(fieldProfiles))
	for i, p := range fieldProfiles {
		hint := gtk.NewLabel(hintFor(p))
		hint.SetXAlign(0)
		hint.SetWrap(true)
		hint.AddCSSClass("dim-label")
		scroll := gtk.NewScrolledWindow()
		scroll.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
		scroll.SetVExpand(true)
		restore := gtk.NewButtonWithLabel("Restore defaults")
		restore.SetHAlign(gtk.AlignEnd)
		restore.ConnectClicked(func() {
			a.fieldsEdited(p, a.setProfileFields(p, p.defaults()))
		})
		page := gtk.NewBox(gtk.OrientationVertical, 8)
		page.SetMarginTop(10)
		page.SetMarginBottom(10)
		page.SetMarginStart(10)
		page.SetMarginEnd(10)
		page.Append(hint)
		page.Append(scroll)
		page.Append(restore)
		ui.pages[i], ui.restore[i] = scroll, restore
		ui.notebook.AppendPage(page, gtk.NewLabel(p.title()))
	}
	// Open on the columns of the Folder in view.
	if i := slices.Index(fieldProfiles, columnProfile(a.explorer.CurrentProfile())); i >= 0 {
		ui.notebook.SetCurrentPage(i)
	}
	box := gtk.NewBox(gtk.OrientationVertical, 0)
	box.Append(a.buildChildSizesRow())
	box.Append(ui.notebook)
	ui.win.SetChild(box)
}

// buildChildSizesRow is the switch that turns child Folder sizes on and
// off. Core saves the choice and starts or stops the scans at once.
func (a *app) buildChildSizesRow() gtk.Widgetter {
	ui := &a.prefs
	title := gtk.NewLabel("Calculate Folder sizes")
	title.SetXAlign(0)
	hint := gtk.NewLabel("Show each Folder's total size in the Size column. This reads every Folder inside it.")
	hint.SetXAlign(0)
	hint.SetWrap(true)
	hint.AddCSSClass("dim-label")
	text := gtk.NewBox(gtk.OrientationVertical, 2)
	text.SetHExpand(true)
	text.Append(title)
	text.Append(hint)
	ui.childSizes = gtk.NewSwitch()
	ui.childSizes.SetVAlign(gtk.AlignCenter)
	ui.childSizes.SetActive(a.explorer.ChildFolderSizes())
	ui.childSizes.ConnectStateSet(func(on bool) bool {
		if on != a.explorer.ChildFolderSizes() {
			if err := a.explorer.SetChildFolderSizes(a.ctx, on); err != nil {
				a.setStatus("Folder sizes: " + err.Error())
				glib.IdleAdd(func() { ui.childSizes.SetActive(a.explorer.ChildFolderSizes()) })
			}
		}
		return false
	})
	title.SetMnemonicWidget(ui.childSizes)
	row := gtk.NewBox(gtk.OrientationHorizontal, 12)
	row.SetMarginTop(10)
	row.SetMarginStart(10)
	row.SetMarginEnd(10)
	row.Append(text)
	row.Append(ui.childSizes)
	return row
}

func hintFor(p fieldProfile) string {
	if p.preview {
		return "Fields under the preview image when the selection is in a " + string(p.folder) + "."
	}
	return "Detail view columns of a " + string(p.folder) + ", left to right."
}

// fillPrefs rebuilds every page's field editor from core.
func (a *app) fillPrefs() {
	ui := &a.prefs
	if ui.win == nil {
		return
	}
	ui.childSizes.SetActive(a.explorer.ChildFolderSizes())
	for i, p := range fieldProfiles {
		var editor *gtk.Box
		editor, ui.rows[i] = a.fieldEditor(p)
		ui.pages[i].SetChild(editor)
		ui.restore[i].SetSensitive(!slices.Equal(a.profileFields(p), p.defaults()))
	}
}
