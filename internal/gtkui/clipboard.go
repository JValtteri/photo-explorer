package gtkui

import (
	"context"
	"fmt"
	"log"
	"path"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// fileProvider offers Entries as text/uri-list (Nautilus, Dolphin, drops),
// x-special/gnome-copied-files (GNOME-family clipboard), the KDE cut marker
// and plain text.
func (a *app) fileProvider(paths []string, cut, clipboard bool) *gdk.ContentProvider {
	uris := make([]string, len(paths))
	for i, p := range paths {
		uris[i] = a.fs.URI(p)
	}
	bytes := func(mime, data string) *gdk.ContentProvider {
		return gdk.NewContentProviderForBytes(mime, glib.NewBytesWithGo([]byte(data)))
	}
	providers := []*gdk.ContentProvider{bytes(mimeURIList, formatURIList(uris))}
	if clipboard {
		providers = append(providers, bytes(mimeGnomeCopiedFile, formatGnomeCopiedFiles(cut, uris)))
		kde := "0"
		if cut {
			kde = "1"
		}
		providers = append(providers, bytes(mimeKDECut, kde))
	}
	providers = append(providers, bytes(mimeTextPlain, strings.Join(paths, "\n")))
	return gdk.NewContentProviderUnion(providers)
}

func (a *app) copySelection(cut bool) {
	paths := a.selectedPaths()
	if len(paths) == 0 {
		a.setStatus("nothing selected")
		return
	}
	a.win.Clipboard().SetContent(a.fileProvider(paths, cut, true))
	verb := "copied"
	if cut {
		verb = "cut"
	}
	a.setStatus(fmt.Sprintf("%s %d Entries to the clipboard", verb, len(paths)))
}

// paste reads the clipboard in the richest format offered, then copies (or
// moves, for a cut) the Files into the current Folder.
func (a *app) paste() {
	a.readClipboard(func(cut bool, uris []string, err error) {
		if err != nil {
			a.setStatus("paste: " + err.Error())
			return
		}
		a.pasteURIs(cut, uris)
	})
}

// pasteURIs copies or moves the Files into the current Folder and selects
// them there.
func (a *app) pasteURIs(cut bool, uris []string) {
	paths := make([]string, len(uris))
	for i, u := range uris {
		paths[i] = a.fs.pathOf(gio.NewFileForURI(u))
	}
	dest := a.explorer.CurrentFolder()
	log.Printf("paste: cut=%v %d Entries -> %s", cut, len(paths), dest)
	pasted := func() []string {
		out := make([]string, len(paths))
		for i, p := range paths {
			out[i] = path.Join(dest, path.Base(p))
		}
		return out
	}
	if cut {
		a.operate("paste", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Move(ctx, paths, dest) },
			pasted, fmt.Sprintf("moved %d Entries here", len(paths)))
		a.win.Clipboard().SetText("")
		return
	}
	a.operate("paste", func(ctx context.Context) ([]core.Entry, error) { return a.explorer.Copy(ctx, paths, dest) },
		pasted, fmt.Sprintf("copied %d Entries here", len(paths)))
}

// readClipboard calls done on the main thread.
func (a *app) readClipboard(done func(cut bool, uris []string, err error)) {
	cb := a.win.Clipboard()
	formats := cb.Formats()
	log.Printf("clipboard formats: %s", formats.String())
	var mime string
	for _, m := range []string{mimeGnomeCopiedFile, mimeURIList} {
		if formats.ContainMIMEType(m) {
			mime = m
			break
		}
	}
	if mime == "" {
		done(false, nil, fmt.Errorf("clipboard holds no Files (%s)", formats.String()))
		return
	}
	kdeCut := formats.ContainMIMEType(mimeKDECut)
	cb.ReadAsync(a.ctx, []string{mime}, 0, func(res gio.AsyncResulter) {
		_, stream, err := cb.ReadFinish(res)
		if err != nil {
			done(false, nil, err)
			return
		}
		// The read runs off the main loop: for a local clipboard GTK writes
		// the other end of this pipe from the main loop.
		go func() {
			data, err := readStream(stream)
			glib.IdleAdd(func() {
				if err != nil {
					done(false, nil, err)
					return
				}
				if mime == mimeGnomeCopiedFile {
					cut, uris, err := parseGnomeCopiedFiles(data)
					done(cut, uris, err)
					return
				}
				if !kdeCut {
					done(false, parseURIList(data), nil)
					return
				}
				a.readKDECut(cb, func(cut bool) { done(cut, parseURIList(data), nil) })
			})
		}()
	})
}

func (a *app) readKDECut(cb *gdk.Clipboard, done func(cut bool)) {
	cb.ReadAsync(a.ctx, []string{mimeKDECut}, 0, func(res gio.AsyncResulter) {
		_, stream, err := cb.ReadFinish(res)
		if err != nil {
			done(false)
			return
		}
		go func() {
			data, _ := readStream(stream)
			glib.IdleAdd(func() { done(strings.HasPrefix(data, "1")) })
		}()
	})
}

func readStream(stream gio.InputStreamer) (string, error) {
	in := gio.BaseInputStream(stream)
	defer in.Close(context.Background())
	var out []byte
	buf := make([]byte, 64*1024)
	for {
		n, err := in.Read(context.Background(), buf)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return string(out), nil
		}
		out = append(out, buf[:n]...)
	}
}
