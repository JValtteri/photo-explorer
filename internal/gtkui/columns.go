package gtkui

import (
	"fmt"
	"slices"
	"unsafe"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// widthSaveDelay debounces SetFieldWidth while a column is being resized.
const widthSaveDelay = 500

// numericFields are right-aligned in the detail view.
var numericFields = map[core.MetadataField]bool{
	core.SizeField: true, core.FocalLengthField: true, core.ExposureTimeField: true,
	core.ISOField: true, core.ApertureField: true, core.ResolutionField: true,
}

// column returns the ColumnViewColumn of a Metadata Field, creating it on
// first use. Columns are reused when the profile changes, so their cell
// factories and signal handlers are set up once.
func (a *app) column(field core.MetadataField) *gtk.ColumnViewColumn {
	if col, ok := a.cols[field]; ok {
		return col
	}
	col := gtk.NewColumnViewColumn(string(field), &a.cellFactory(field).ListItemFactory)
	col.SetID(string(field))
	col.SetResizable(true)
	// A no-op sorter only makes the header clickable and shows the arrow;
	// the order itself comes from core (ClickFieldHeader).
	col.SetSorter(&gtk.NewCustomSorter(func(_, _ unsafe.Pointer) int { return 0 }).Sorter)
	col.NotifyProperty("fixed-width", func() { a.widthChanged(field, col) })
	a.cols[field] = col
	return col
}

// syncColumns rebuilds the columns from core's current profile when its
// fields, order or the profile itself changed since the last call. Saved
// widths are fixed widths; only the last column expands into spare room,
// with its saved width as the minimum, so the other columns keep theirs.
func (a *app) syncColumns() {
	fields := a.explorer.VisibleFields()
	profile := a.explorer.CurrentProfile()
	if profile == a.shownProfile && slices.Equal(fields, a.shownFields) {
		return
	}
	a.syncing = true
	cols := a.view.Columns()
	for cols.NItems() > 0 {
		a.view.RemoveColumn(cols.Item(0).Cast().(*gtk.ColumnViewColumn))
	}
	for i, field := range fields {
		col := a.column(field)
		col.SetFixedWidth(a.explorer.FieldWidth(field))
		col.SetExpand(i == len(fields)-1)
		a.view.AppendColumn(col)
	}
	a.syncing = false
	a.shownFields, a.shownProfile = fields, profile
	a.syncSortIndicator()
}

// syncSortIndicator makes the header arrow show core's sort state.
func (a *app) syncSortIndicator() {
	st := a.explorer.CurrentSort()
	a.syncing = true
	defer func() { a.syncing = false }()
	if st.Direction == core.SortDefault || !slices.Contains(a.shownFields, st.Field) {
		a.view.SortByColumn(nil, gtk.SortAscending)
		return
	}
	dir := gtk.SortAscending
	if st.Direction == core.SortDescending {
		dir = gtk.SortDescending
	}
	a.view.SortByColumn(a.cols[st.Field], dir)
}

// onSortChanged turns a header click into ClickFieldHeader, which cycles
// ascending, descending and the default order. GTK's own two-state toggle
// is overwritten with core's state afterwards.
func (a *app) onSortChanged() {
	if a.syncing {
		return
	}
	cvs, ok := a.view.Sorter().Cast().(*gtk.ColumnViewSorter)
	if !ok {
		return
	}
	col := cvs.PrimarySortColumn()
	if col == nil {
		return // GTK clearing before a set; the set follows
	}
	if err := a.explorer.ClickFieldHeader(a.ctx, core.MetadataField(col.ID())); err != nil {
		a.setStatus("sort: " + err.Error())
	}
	a.syncSortIndicator()
	a.show(a.explorer.Entries())
}

// widthChanged saves a resized column's width once resizing pauses.
func (a *app) widthChanged(field core.MetadataField, col *gtk.ColumnViewColumn) {
	if a.syncing {
		return
	}
	if h, ok := a.widthTimers[field]; ok {
		glib.SourceRemove(h)
	}
	profile := a.shownProfile
	a.widthTimers[field] = glib.TimeoutAdd(widthSaveDelay, func() bool {
		delete(a.widthTimers, field)
		if w := col.FixedWidth(); w > 0 {
			if err := a.explorer.SetFieldWidth(a.ctx, profile, field, w); err != nil {
				a.setStatus("column width: " + err.Error())
			}
		}
		return false
	})
}

// onColumnsChanged notices header drags: GTK moves the column itself, then
// the new order is written to core with MoveProfileField once the move
// (a removal and an insertion) is complete.
func (a *app) onColumnsChanged() {
	if a.syncing || a.reorderPending {
		return
	}
	a.reorderPending = true
	glib.IdleAdd(func() {
		a.reorderPending = false
		a.applyHeaderOrder()
	})
}

func (a *app) applyHeaderOrder() {
	var order []core.MetadataField
	cols := a.view.Columns()
	for i := uint(0); i < cols.NItems(); i++ {
		order = append(order, core.MetadataField(cols.Item(i).Cast().(*gtk.ColumnViewColumn).ID()))
	}
	if slices.Equal(order, a.shownFields) {
		return
	}
	profile := a.shownProfile
	for _, m := range reorderMoves(a.shownFields, order) {
		if err := a.explorer.MoveProfileField(a.ctx, profile, m.field, m.delta); err != nil {
			a.setStatus("reorder: " + err.Error())
			break
		}
	}
	a.shownFields = nil // force a rebuild from core's order
	a.syncColumns()
}

type fieldMove struct {
	field core.MetadataField
	delta int
}

// reorderMoves returns single-step MoveProfileField calls that turn current
// into target. MoveProfileField swaps two positions, so only ±1 steps are
// plain moves. Fields missing from either list are ignored.
func reorderMoves(current, target []core.MetadataField) []fieldMove {
	work := slices.Clone(current)
	var moves []fieldMove
	i := 0
	for _, field := range target {
		j := slices.Index(work, field)
		if j < 0 {
			continue
		}
		for ; j > i; j-- {
			work[j-1], work[j] = work[j], work[j-1]
			moves = append(moves, fieldMove{field, -1})
		}
		i++
	}
	return moves
}

// isHeaderAt reports whether (x, y) in the ColumnView's coordinates is on
// its header row, the view's first child.
func (a *app) isHeaderAt(x, y float64) bool {
	header := a.view.FirstChild()
	picked := a.view.Pick(x, y, gtk.PickDefault)
	for picked != nil {
		w := gtk.BaseWidget(picked)
		if widgetID(w) == widgetID(a.view) {
			return false
		}
		if widgetID(w) == widgetID(header) {
			return true
		}
		picked = w.Parent()
	}
	return false
}

func (a *app) buildHeaderMenu() {
	click := gtk.NewGestureClick()
	click.SetButton(gdk.BUTTON_SECONDARY)
	click.ConnectPressed(func(_ int, x, y float64) {
		if a.isHeaderAt(x, y) || len(a.shownFields) == 0 {
			a.openChooser(x, y)
			click.SetState(gtk.EventSequenceClaimed)
		}
	})
	a.view.AddController(click)
}

// chooser is the column chooser popover: the field editor (fieldEditor)
// for the profile that was in view when it opened.
type chooser struct {
	pop     *gtk.Popover
	profile fieldProfile
	rows    map[core.MetadataField]fieldRow
}

func (a *app) openChooser(x, y float64) {
	a.closeChooser()
	c := &chooser{pop: gtk.NewPopover(), profile: columnProfile(a.shownProfile)}
	c.pop.SetParent(a.view)
	rect := gdk.NewRectangle(int(x), int(y), 1, 1)
	c.pop.SetPointingTo(&rect)
	c.pop.SetPosition(gtk.PosBottom)
	a.chooser = c
	a.fillChooser()
	c.pop.Popup()
}

func (a *app) closeChooser() {
	if a.chooser != nil {
		a.chooser.pop.Popdown()
		a.chooser.pop.Unparent()
		a.chooser = nil
	}
}

func (a *app) fillChooser() {
	c := a.chooser
	box := gtk.NewBox(gtk.OrientationVertical, 2)
	title := gtk.NewLabel(fmt.Sprintf("Columns — %s", c.profile.folder))
	title.AddCSSClass("heading")
	title.SetXAlign(0)
	box.Append(title)
	var editor gtk.Widgetter
	editor, c.rows = a.fieldEditor(c.profile)
	box.Append(editor)
	c.pop.SetChild(box)
}

// fieldRow is one Metadata Field in a field editor.
type fieldRow struct {
	check    *gtk.CheckButton
	up, down *gtk.Button
}

// fieldEditor lists a profile's shown fields in their order, then the
// hidden ones in catalog order: a check to show or hide each field and
// up/down buttons to move the shown ones. The column chooser and the
// preferences window both use it; edits go through core at once.
func (a *app) fieldEditor(p fieldProfile) (*gtk.Box, map[core.MetadataField]fieldRow) {
	fields := a.profileFields(p)
	rows := map[core.MetadataField]fieldRow{}
	upTip, downTip := "Move left", "Move right"
	if p.preview {
		upTip, downTip = "Move up", "Move down"
	}
	box := gtk.NewBox(gtk.OrientationVertical, 2)
	for _, field := range editorOrder(fields) {
		shown := core.FieldIndex(fields, field)
		row := gtk.NewBox(gtk.OrientationHorizontal, 2)
		check := gtk.NewCheckButtonWithLabel(string(field))
		check.SetActive(shown >= 0)
		check.SetHExpand(true)
		// Columns keep one field so the header stays there to right-click;
		// the preview may show none.
		check.SetSensitive(!(shown >= 0 && len(fields) == 1 && !p.preview))
		check.ConnectToggled(func() { a.setFieldShown(p, field, check.Active()) })
		up := gtk.NewButtonFromIconName("go-up-symbolic")
		up.AddCSSClass("flat")
		up.SetTooltipText(upTip)
		up.SetSensitive(shown > 0)
		up.ConnectClicked(func() { a.moveField(p, field, -1) })
		down := gtk.NewButtonFromIconName("go-down-symbolic")
		down.AddCSSClass("flat")
		down.SetTooltipText(downTip)
		down.SetSensitive(shown >= 0 && shown < len(fields)-1)
		down.ConnectClicked(func() { a.moveField(p, field, 1) })
		row.Append(check)
		row.Append(up)
		row.Append(down)
		box.Append(row)
		rows[field] = fieldRow{check, up, down}
	}
	return box, rows
}

// editorOrder is the shown fields, then the hidden ones in catalog order.
func editorOrder(fields []core.MetadataField) []core.MetadataField {
	order := slices.Clone(fields)
	for _, f := range core.AllMetadataFields {
		if !slices.Contains(order, f) {
			order = append(order, f)
		}
	}
	return order
}

// toggleField returns fields with field appended or removed, and whether
// that changed anything.
func toggleField(fields []core.MetadataField, field core.MetadataField, shown bool) ([]core.MetadataField, bool) {
	fields = slices.Clone(fields)
	i := core.FieldIndex(fields, field)
	switch {
	case shown && i < 0:
		return append(fields, field), true
	case !shown && i >= 0:
		return slices.Delete(fields, i, i+1), true
	}
	return fields, false
}

// setFieldShown adds a field at the end of a profile or removes it.
func (a *app) setFieldShown(p fieldProfile, field core.MetadataField, shown bool) {
	fields, changed := toggleField(a.profileFields(p), field, shown)
	if !changed {
		return
	}
	a.fieldsEdited(p, a.setProfileFields(p, fields))
}

func (a *app) moveField(p fieldProfile, field core.MetadataField, delta int) {
	a.fieldsEdited(p, a.moveProfileField(p, field, delta))
}
