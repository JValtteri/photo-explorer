package gtkui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/diamondburned/gotk4/pkg/gio/v2"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestCrumbLabels(t *testing.T) {
	crumbs := []core.Breadcrumb{{Name: "/", Path: "/"}, {Name: "srv", Path: "/srv"}}
	got := crumbLabels("sftp://me@nas", crumbs)
	want := []core.Breadcrumb{{Name: "sftp://me@nas", Path: "/"}, {Name: "srv", Path: "/srv"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("remote: got %+v", got)
	}
	if crumbs[0].Name != "/" {
		t.Error("crumbLabels changed its input")
	}
	if got := crumbLabels("", crumbs); !reflect.DeepEqual(got, crumbs) {
		t.Errorf("local: got %+v", got)
	}
	if got := crumbLabels("sftp://h", nil); len(got) != 0 {
		t.Errorf("empty: got %+v", got)
	}
}

func TestContentTypeAndIcon(t *testing.T) {
	cases := []struct {
		entry core.Entry
		ct    string
		icon  string // one of the themed icon names
	}{
		{core.Entry{Name: "DCIM", Kind: core.FolderKind}, "inode/directory", "folder"},
		{core.Entry{Name: "trip.jpg.d", Kind: core.FolderKind}, "inode/directory", "folder"},
		{core.Entry{Name: "IMG_0001.JPG", Kind: core.FileKind}, "image/jpeg", "image-jpeg"},
		{core.Entry{Name: "notes.txt", Kind: core.FileKind}, "text/plain", "text-plain"},
		{core.Entry{Name: "noext", Kind: core.FileKind}, "application/octet-stream", "application-octet-stream"},
	}
	for _, c := range cases {
		ct := contentTypeFor(c.entry)
		if ct != c.ct {
			t.Errorf("contentTypeFor(%s) = %q, want %q", c.entry.Name, ct, c.ct)
			continue
		}
		names := themedNames(gio.ContentTypeGetIcon(ct))
		if !slices.Contains(names, c.icon) {
			t.Errorf("icon for %s: %v, want %q among them", ct, names, c.icon)
		}
	}
}
