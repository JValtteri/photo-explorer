package ui

import (
	"log"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// syncPreferencesPanel places the non-modal preferences panel above the status
// label. A preferences panel is never a modal dialog: only destructive
// confirmations are allowed to block the rest of the window.
func (s *Shell) syncPreferencesPanel() {
	if s.prefsShown {
		s.prefsPanel.Show()
	} else {
		s.prefsPanel.Hide()
	}
	s.bottomPanel.Objects = []fyne.CanvasObject{s.prefsPanel, s.status}
	s.bottomPanel.Refresh()
	s.root.Refresh()
}

func (s *Shell) togglePreferences() {
	s.prefsShown = !s.prefsShown
	if s.prefsShown {
		s.prefsProfile = s.explorer.CurrentProfile()
		s.prefsPanel = s.newPreferencesPanel()
		s.prefsButton.SetText("Hide preferences")
	} else {
		s.prefsButton.SetText("Preferences")
	}
	s.syncPreferencesPanel()
}

func (s *Shell) rebuildPreferences() {
	if !s.prefsShown {
		return
	}
	s.prefsPanel = s.newPreferencesPanel()
	s.syncPreferencesPanel()
}

func (s *Shell) newPreferencesPanel() fyne.CanvasObject {
	profile := s.prefsProfile
	detail := s.explorer.Profile(profile)

	profileSelect := widget.NewSelect(
		[]string{string(core.PhotoFolderProfile), string(core.RegularFolderProfile)}, nil,
	)
	profileSelect.SetSelected(string(profile))
	profileSelect.OnChanged = func(value string) {
		s.prefsProfile = core.FolderProfile(value)
		s.rebuildPreferences()
	}

	var widthEntry *widget.Entry
	selectedLabel := widget.NewLabel("Select a field to edit its width")
	widthEntry = widget.NewEntry()
	widthEntry.SetText(strconv.Itoa(s.explorer.FieldWidth(core.NameField)))
	widthEntry.OnSubmitted = func(value string) {
		field := s.prefsSelectedField
		if !fieldExists(field) {
			return
		}
		width, err := strconv.Atoi(value)
		if err != nil {
			log.Printf("field width %q: %v", value, err)
			return
		}
		s.applyPreference(s.explorer.SetFieldWidth(s.ctx, profile, field, width))
	}

	fields := detail.Fields
	fieldList := widget.NewList(
		func() int { return len(core.AllMetadataFields) },
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewCheck("", nil),
				widget.NewButton("↑", nil),
				widget.NewButton("↓", nil),
			)
		},
		func(id widget.ListItemID, object fyne.CanvasObject) {
			field := core.AllMetadataFields[id]
			row := object.(*fyne.Container)
			check := row.Objects[0].(*widget.Check)
			up := row.Objects[1].(*widget.Button)
			down := row.Objects[2].(*widget.Button)

			// SetChecked invokes OnChanged, so detach the callback while
			// rendering the persisted state.
			check.OnChanged = nil
			check.SetText(string(field))
			check.SetChecked(containsField(fields, field))
			check.OnChanged = func(checked bool) {
				s.setFieldEnabled(profile, field, checked)
			}

			up.OnTapped, down.OnTapped = nil, nil
			up.Disable()
			down.Disable()
			index := fieldIndex(fields, field)
			if index >= 0 {
				if index > 0 {
					up.OnTapped = func() { s.movePreferenceField(profile, field, -1) }
					up.Enable()
				}
				if index < len(fields)-1 {
					down.OnTapped = func() { s.movePreferenceField(profile, field, 1) }
					down.Enable()
				}
			}
		},
	)
	fieldList.OnSelected = func(id widget.ListItemID) {
		field := core.AllMetadataFields[id]
		s.prefsSelectedField = field
		selectedLabel.SetText("Selected field: " + string(field))
		widthEntry.SetText(strconv.Itoa(s.explorer.Profile(profile).Widths[field]))
	}

	content := container.NewVBox(
		container.NewHBox(widget.NewLabel("Detail profile"), profileSelect),
		widget.NewLabel("Fields, order and widths"),
		container.NewGridWrap(fyne.NewSize(420, 220), fieldList),
		container.NewHBox(selectedLabel, widget.NewLabel("Width (px)"), widthEntry),
		widget.NewButton("Close preferences", s.togglePreferences),
	)
	return widget.NewCard("Preferences", "Applied to the current Folder by its classification", content)
}

func (s *Shell) setFieldEnabled(profile core.FolderProfile, field core.MetadataField, enabled bool) {
	fields := append([]core.MetadataField(nil), s.explorer.Profile(profile).Fields...)
	index := fieldIndex(fields, field)
	if enabled && index < 0 {
		fields = append(fields, field)
	} else if !enabled && index >= 0 {
		fields = append(fields[:index], fields[index+1:]...)
	}
	s.applyPreference(s.explorer.SetProfileFields(s.ctx, profile, fields))
}

func (s *Shell) movePreferenceField(profile core.FolderProfile, field core.MetadataField, delta int) {
	s.applyPreference(s.explorer.MoveProfileField(s.ctx, profile, field, delta))
}

func (s *Shell) applyPreference(err error) {
	if err != nil {
		log.Printf("save preference: %v", err)
		return
	}
	s.refreshColumns()
	s.rebuildPreferences()
}

func containsField(fields []core.MetadataField, field core.MetadataField) bool {
	return fieldIndex(fields, field) >= 0
}

func fieldIndex(fields []core.MetadataField, field core.MetadataField) int {
	for index, candidate := range fields {
		if candidate == field {
			return index
		}
	}
	return -1
}

func fieldExists(field core.MetadataField) bool {
	return fieldIndex(core.AllMetadataFields, field) >= 0
}
