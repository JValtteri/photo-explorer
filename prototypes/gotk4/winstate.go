package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// Window state and app icon (ticket 27). Core's Preferences hold the
// preview panel's state but not the window size or the folder tree, so the
// prototype keeps those in a small file of its own next to the shared
// preferences.json.

const (
	defaultWindowWidth  = 1000
	defaultWindowHeight = 650
	appIconName         = "photo-explorer"
)

// windowState is what the GTK4 window restores on the next start.
type windowState struct {
	Width      int
	Height     int
	Maximized  bool `json:",omitempty"`
	TreeHidden bool `json:",omitempty"`
	TreeWidth  int  `json:",omitempty"`
}

func defaultWindowState() windowState {
	return windowState{Width: defaultWindowWidth, Height: defaultWindowHeight, TreeWidth: defaultTreeWidth}
}

func windowStatePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "photo-explorer", "gtk4-window.json"), nil
}

// loadWindowState reads the saved state; a missing or damaged file, or a
// size too small to be meant, gives the defaults.
func loadWindowState(path string) (windowState, error) {
	s := defaultWindowState()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var saved windowState
	if err := json.Unmarshal(data, &saved); err != nil {
		return s, err
	}
	if saved.Width >= 200 && saved.Height >= 150 {
		s.Width, s.Height = saved.Width, saved.Height
	}
	if saved.TreeWidth > 0 {
		s.TreeWidth = saved.TreeWidth
	}
	s.Maximized, s.TreeHidden = saved.Maximized, saved.TreeHidden
	return s, nil
}

func saveWindowState(path string, s windowState) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// restoreWindowState applies the saved size and tree width before the
// window is shown; the tree's visibility follows once it is built.
func (a *app) restoreWindowState() windowState {
	s := defaultWindowState()
	if path, err := windowStatePath(); err == nil {
		if s, err = loadWindowState(path); err != nil {
			log.Print("window state: ", err)
		}
	}
	a.win.SetDefaultSize(s.Width, s.Height)
	if s.Maximized {
		a.win.Maximize()
	}
	a.treeWidth = s.TreeWidth
	return s
}

// currentWindowState is the window as it is now. GTK keeps the default
// size up to date while the user resizes an unmaximized window.
func (a *app) currentWindowState() windowState {
	w, h := a.win.DefaultSize()
	s := windowState{Width: w, Height: h, Maximized: a.win.IsMaximized(), TreeHidden: !a.treeScroll.Visible(), TreeWidth: a.treeWidth}
	if a.treeScroll.Visible() {
		s.TreeWidth = a.paned.Position()
	}
	return s
}

func (a *app) saveWindowState() error {
	path, err := windowStatePath()
	if err != nil {
		return err
	}
	return saveWindowState(path, a.currentWindowState())
}

//go:embed photo-explorer.png
var appIconPNG []byte

// installAppIcon puts the app icon (assets/icon.png) where the icon theme
// finds it and makes it every window's icon. On Wayland the compositor
// takes the icon from the desktop file matching the application ID
// instead, so this shows on X11 and in GTK's own dialogs.
func (a *app) installAppIcon() {
	cache, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir := filepath.Join(cache, "photo-explorer-gtk4", "icons")
	file := filepath.Join(dir, appIconName+".png")
	if old, err := os.ReadFile(file); err != nil || string(old) != string(appIconPNG) {
		if os.MkdirAll(dir, 0o755) != nil || os.WriteFile(file, appIconPNG, 0o644) != nil {
			return
		}
	}
	gtk.IconThemeGetForDisplay(a.win.Widget.Display()).AddSearchPath(dir)
	gtk.WindowSetDefaultIconName(appIconName)
	a.win.SetIconName(appIconName)
}
