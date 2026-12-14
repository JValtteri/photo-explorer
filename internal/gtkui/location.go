package gtkui

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// splitLocation turns a command-line location into the root URI of a GIO
// mount and a POSIX path inside it. core.Explorer runs path.Clean/path.Dir on
// Folder strings, so it cannot carry "sftp://host/dir" (Clean would collapse
// the "//"). Each adapter instance is therefore rooted at one mount and core
// only ever sees "/dir"-style paths. The root is "" for the local filesystem.
func splitLocation(arg string) (root, p string, err error) {
	if !strings.Contains(arg, "://") {
		if arg == "~" || strings.HasPrefix(arg, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", "", err
			}
			arg = home + arg[1:]
		}
		abs, err := filepath.Abs(arg)
		if err != nil {
			return "", "", err
		}
		return "", abs, nil
	}
	u, err := url.Parse(arg)
	if err != nil {
		return "", "", fmt.Errorf("parse location %q: %w", arg, err)
	}
	p = u.Path
	if p == "" {
		p = "/"
	}
	p = path.Clean(p)
	if u.Scheme == "file" {
		return "", p, nil
	}
	root = u.Scheme + "://"
	if u.User != nil {
		root += u.User.String() + "@"
	}
	root += u.Host
	return root, p, nil
}

// joinURI builds the URI of a mount-relative POSIX path, escaping each
// segment.
func joinURI(root, p string) string {
	segments := strings.Split(strings.Trim(path.Clean(p), "/"), "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return root + "/" + strings.Join(segments, "/")
}

// uriToPath is the inverse of joinURI. ok is false when the URI is not inside
// the root (a foreign location, such as a drop from another mount).
func uriToPath(root, uri string) (p string, ok bool) {
	if !strings.HasPrefix(uri, root+"/") && uri != root {
		return "", false
	}
	rest := strings.TrimPrefix(uri, root)
	unescaped, err := url.PathUnescape(rest)
	if err != nil {
		return "", false
	}
	if unescaped == "" {
		unescaped = "/"
	}
	return path.Clean(unescaped), true
}

// crumbLabels names the root breadcrumb after the mount for GVfs locations,
// so "sftp://host" is shown rather than "/".
func crumbLabels(root string, crumbs []core.Breadcrumb) []core.Breadcrumb {
	out := append([]core.Breadcrumb(nil), crumbs...)
	if root != "" && len(out) > 0 && out[0].Path == "/" {
		out[0].Name = root
	}
	return out
}

// splitCompletion cuts location text at its last "/" into the Folder part,
// kept as typed ("~/", "sftp://host/dir/"), and the name prefix to
// complete. ok is false when there is no Folder to list: no "/" at all, or
// only the "//" of a URI scheme.
func splitCompletion(text string) (dir, prefix string, ok bool) {
	i := strings.LastIndex(text, "/")
	if i < 0 {
		return "", text, false
	}
	dir, prefix = text[:i+1], text[i+1:]
	if strings.HasSuffix(dir, "://") {
		return "", "", false
	}
	return dir, prefix, true
}

// completeLocation is shell-style Tab completion of location text against
// the names of the Folders in its Folder part. One match completes and
// adds "/"; several complete to their longest common prefix. Hidden
// Folders match only a prefix starting with ".". Names are percent-escaped
// in URIs. matches are the candidate names as they would be inserted,
// sorted; the text is returned unchanged when nothing matches.
func completeLocation(text string, folders []string) (completed string, matches []string) {
	if text == "~" {
		return "~/", nil
	}
	dir, prefix, ok := splitCompletion(text)
	if !ok {
		return text, nil
	}
	uri := strings.Contains(dir, "://")
	for _, name := range folders {
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		if uri {
			name = url.PathEscape(name)
		}
		if strings.HasPrefix(name, prefix) {
			matches = append(matches, name)
		}
	}
	switch len(matches) {
	case 0:
		return text, nil
	case 1:
		return dir + matches[0] + "/", matches
	}
	slices.Sort(matches)
	common := matches[0]
	for _, m := range matches[1:] {
		common = commonPrefix(common, m)
	}
	return dir + common, matches
}

// commonPrefix is the longest common prefix of a and b, cut at a rune
// boundary.
func commonPrefix(a, b string) string {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	for n > 0 && n < len(a) && !utf8.RuneStart(a[n]) {
		n--
	}
	return a[:n]
}
