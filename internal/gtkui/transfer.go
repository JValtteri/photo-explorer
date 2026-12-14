package gtkui

import (
	"errors"
	"strings"
)

// MIME types used for file exchange with other file managers.
const (
	mimeURIList         = "text/uri-list"
	mimeGnomeCopiedFile = "x-special/gnome-copied-files"
	mimeTextPlain       = "text/plain;charset=utf-8"
	mimeKDECut          = "application/x-kde-cutselection"
)

// formatURIList renders RFC 2483 text/uri-list (CRLF separated).
func formatURIList(uris []string) string {
	var b strings.Builder
	for _, u := range uris {
		b.WriteString(u)
		b.WriteString("\r\n")
	}
	return b.String()
}

// parseURIList reads text/uri-list, skipping comments and blank lines.
func parseURIList(data string) []string {
	var uris []string
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		uris = append(uris, line)
	}
	return uris
}

// formatGnomeCopiedFiles renders the Nautilus/Nemo/Caja clipboard format:
// "copy" or "cut", then one URI per line, LF separated, no trailing newline.
func formatGnomeCopiedFiles(cut bool, uris []string) string {
	op := "copy"
	if cut {
		op = "cut"
	}
	return strings.Join(append([]string{op}, uris...), "\n")
}

// parseGnomeCopiedFiles reads x-special/gnome-copied-files.
func parseGnomeCopiedFiles(data string) (cut bool, uris []string, err error) {
	data = strings.TrimRight(data, "\x00")
	lines := strings.Split(data, "\n")
	switch strings.TrimSpace(lines[0]) {
	case "copy":
	case "cut":
		cut = true
	default:
		return false, nil, errors.New("x-special/gnome-copied-files: first line must be copy or cut")
	}
	return cut, parseURIList(strings.Join(lines[1:], "\n")), nil
}
