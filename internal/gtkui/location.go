package gtkui

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// splitLocation turns a command-line location into the root URI of a GIO
// mount and a POSIX path inside it. core.Explorer runs path.Clean/path.Dir on
// Folder strings, so it cannot carry "sftp://host/dir" (Clean would collapse
// the "//"). Each adapter instance is therefore rooted at one mount and core
// only ever sees "/dir"-style paths. The root is "" for the local filesystem.
func splitLocation(arg string) (root, p string, err error) {
	if !strings.Contains(arg, "://") {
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
