# Fyne as the UI toolkit

**Superseded:** the GTK4 UI (gotk4, `internal/gtkui`) replaced Fyne in tickets 33 and 34; the Fyne UI and dependency were removed.

Photo Explorer is a Linux desktop app whose detail view needs a sortable, virtualized metadata table, a column chooser, and a collapsible preview panel. We chose Fyne over GTK4/gotk4, Wails, and Qt because it gives us virtualized `Table` and split panes, cgo-free application code, and simple Linux packaging without a WebKitGTK or Qt runtime dependency. The trade-off is a custom Fyne look rather than native GTK widgets, and sorting, column chooser, and split collapse are implemented by us rather than supplied by the toolkit.
