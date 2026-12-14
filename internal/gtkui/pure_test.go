package gtkui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

func TestSplitLocation(t *testing.T) {
	cases := []struct{ in, root, path string }{
		{"/home/u/Pictures", "", "/home/u/Pictures"},
		{"file:///home/u/My%20Photos", "", "/home/u/My Photos"},
		{"sftp://nas.local/srv/photos/", "sftp://nas.local", "/srv/photos"},
		{"sftp://me@nas.local:2222/a", "sftp://me@nas.local:2222", "/a"},
		{"davs://cloud.example/remote.php/dav", "davs://cloud.example", "/remote.php/dav"},
		{"smb://server", "smb://server", "/"},
	}
	for _, c := range cases {
		root, p, err := splitLocation(c.in)
		if err != nil || root != c.root || p != c.path {
			t.Errorf("splitLocation(%q) = %q, %q, %v; want %q, %q", c.in, root, p, err, c.root, c.path)
		}
	}
}

func TestURIPathRoundTrip(t *testing.T) {
	root := "sftp://me@nas.local"
	for _, p := range []string{"/", "/srv/photos", "/a b/ä#?.jpg"} {
		uri := joinURI(root, p)
		got, ok := uriToPath(root, uri)
		if !ok || got != p {
			t.Errorf("round trip %q via %q = %q, %v", p, uri, got, ok)
		}
	}
	if _, ok := uriToPath(root, "sftp://other/x"); ok {
		t.Error("foreign URI mapped into root")
	}
	if _, ok := uriToPath(root, "sftp://me@nas.localhost/x"); ok {
		t.Error("prefix-sharing host mapped into root")
	}
}

func TestGnomeCopiedFiles(t *testing.T) {
	uris := []string{"file:///a/b.jpg", "file:///a/c%20d.jpg"}
	for _, cut := range []bool{false, true} {
		data := formatGnomeCopiedFiles(cut, uris)
		gotCut, got, err := parseGnomeCopiedFiles(data)
		if err != nil || gotCut != cut || !reflect.DeepEqual(got, uris) {
			t.Errorf("cut=%v: %q -> %v %v %v", cut, data, gotCut, got, err)
		}
	}
	// Nautilus terminates with a newline; some apps add a NUL.
	if cut, got, err := parseGnomeCopiedFiles("cut\nfile:///x\n\x00"); err != nil || !cut || len(got) != 1 {
		t.Errorf("trailing data: %v %v %v", cut, got, err)
	}
	if _, _, err := parseGnomeCopiedFiles("file:///x"); err == nil {
		t.Error("missing operation line accepted")
	}
}

func TestURIList(t *testing.T) {
	uris := []string{"file:///a", "sftp://h/b"}
	if got := parseURIList("# comment\r\n" + formatURIList(uris) + "\r\n"); !reflect.DeepEqual(got, uris) {
		t.Errorf("got %v", got)
	}
}

func TestModeString(t *testing.T) {
	if got := modeString(0o755, true); got != "drwxr-xr-x" {
		t.Errorf("got %q", got)
	}
	if got := modeString(0o041777, true); got != "dtrwxrwxrwx" {
		t.Errorf("sticky folder = %q", got)
	}
	if got := modeString(0o106755, false); got != "ugrwxr-xr-x" {
		t.Errorf("setuid+setgid file = %q", got)
	}
	if got := modeString(0o640, false); got != "-rw-r-----" {
		t.Errorf("got %q", got)
	}
}

func TestChooseDropAction(t *testing.T) {
	both := gdk.ActionCopy | gdk.ActionMove
	cases := []struct {
		offered  gdk.DragAction
		internal bool
		want     gdk.DragAction
	}{
		{gdk.ActionCopy, true, gdk.ActionCopy}, // Ctrl-drag inside the window
		{gdk.ActionMove, true, gdk.ActionMove},
		{both, true, gdk.ActionMove},
		{both, false, gdk.ActionCopy},
		{both | gdk.ActionLink, false, gdk.ActionCopy},
		{gdk.ActionMove, false, gdk.ActionMove},
		{gdk.ActionLink, false, 0},
	}
	for _, c := range cases {
		if got := chooseDropAction(c.offered, c.internal); got != c.want {
			t.Errorf("chooseDropAction(%v, %v) = %v, want %v", c.offered, c.internal, got, c.want)
		}
	}
}

func TestReorderMoves(t *testing.T) {
	n, ty, s, m := core.NameField, core.TypeField, core.SizeField, core.ModifiedField
	for _, tc := range [][2][]core.MetadataField{
		{{n, ty, s, m}, {n, ty, s, m}},
		{{n, ty, s, m}, {ty, n, s, m}},
		{{n, ty, s, m}, {m, n, ty, s}},
		{{n, ty, s, m}, {n, s, m, ty}},
		{{n, ty, s, m}, {m, s, ty, n}},
	} {
		work := slices.Clone(tc[0])
		for _, mv := range reorderMoves(tc[0], tc[1]) {
			if mv.delta != -1 && mv.delta != 1 {
				t.Fatalf("%v -> %v: step %+v is not a single move", tc[0], tc[1], mv)
			}
			i := slices.Index(work, mv.field)
			work[i], work[i+mv.delta] = work[i+mv.delta], work[i]
		}
		if !slices.Equal(work, tc[1]) {
			t.Errorf("%v -> %v: moves give %v", tc[0], tc[1], work)
		}
	}
}

func TestStemLength(t *testing.T) {
	cases := []struct {
		name string
		kind core.Kind
		want int
	}{
		{"IMG_0001.CR2", core.FileKind, 8},
		{"archive.tar.gz", core.FileKind, 11},
		{"Ääkköset.jpg", core.FileKind, 8}, // characters, not bytes
		{".bashrc", core.FileKind, -1},
		{"README", core.FileKind, -1},
		{"photos.2024", core.FolderKind, -1},
	}
	for _, c := range cases {
		if got := stemLength(core.Entry{Name: c.name, Kind: c.kind}); got != c.want {
			t.Errorf("stemLength(%q, %s) = %d, want %d", c.name, c.kind, got, c.want)
		}
	}
}

func TestToggleFieldAndEditorOrder(t *testing.T) {
	fields := []core.MetadataField{core.NameField, core.SizeField}
	got, changed := toggleField(fields, core.ISOField, true)
	if !changed || !slices.Equal(got, []core.MetadataField{core.NameField, core.SizeField, core.ISOField}) {
		t.Fatalf("show: %v %v", got, changed)
	}
	got, changed = toggleField(fields, core.NameField, false)
	if !changed || !slices.Equal(got, []core.MetadataField{core.SizeField}) || len(fields) != 2 {
		t.Fatalf("hide: %v %v (input %v)", got, changed, fields)
	}
	if _, changed = toggleField(fields, core.SizeField, true); changed {
		t.Fatal("showing a shown field changed the list")
	}
	order := editorOrder([]core.MetadataField{core.SizeField, core.NameField})
	if len(order) != len(core.AllMetadataFields) || order[0] != core.SizeField || order[1] != core.NameField {
		t.Fatalf("editor order %v", order)
	}
}

func TestRendererEnv(t *testing.T) {
	unset := func(string) (string, bool) { return "", false }
	if v, set := rendererEnv(unset); !set || v != "cairo" {
		t.Errorf("unset GSK_RENDERER: got %q, %v; want cairo, true", v, set)
	}
	for _, user := range []string{"ngl", "vulkan", "cairo", ""} {
		lookup := func(k string) (string, bool) { return user, k == "GSK_RENDERER" }
		if v, set := rendererEnv(lookup); set {
			t.Errorf("user GSK_RENDERER=%q overridden with %q", user, v)
		}
	}
}

func TestOneLineFoldsMessages(t *testing.T) {
	if got := oneLine("read a.CR2: parse EXIF\nLibRaw unavailable\n"); got != "read a.CR2: parse EXIF LibRaw unavailable" {
		t.Errorf("oneLine = %q", got)
	}
}

func TestSplitLocationHome(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	for in, want := range map[string]string{"~": "/home/u", "~/Pictures/": "/home/u/Pictures"} {
		if root, p, err := splitLocation(in); err != nil || root != "" || p != want {
			t.Errorf("splitLocation(%q) = %q, %q, %v; want %q", in, root, p, err, want)
		}
	}
}

func TestCompleteLocation(t *testing.T) {
	folders := []string{"Pictures", "Photos", "Public", ".photos", ".config", "My Photos", "Älbum", "Ältere"}
	cases := []struct {
		in, want string
		matches  []string
	}{
		{"/home/u/Pi", "/home/u/Pictures/", []string{"Pictures"}},
		{"/home/u/P", "/home/u/P", []string{"Photos", "Pictures", "Public"}},
		{"/home/u/Ph", "/home/u/Photos/", []string{"Photos"}},
		{"~/Pu", "~/Public/", []string{"Public"}},
		{"~", "~/", nil},
		{"/home/u/.p", "/home/u/.photos/", []string{".photos"}},
		{"/home/u/.", "/home/u/.", []string{".config", ".photos"}},
		{"/home/u/", "/home/u/", []string{"My Photos", "Photos", "Pictures", "Public", "Älbum", "Ältere"}},
		{"/home/u/Äl", "/home/u/Äl", []string{"Älbum", "Ältere"}},
		{"/home/u/x", "/home/u/x", nil},
		{"Pi", "Pi", nil},
		{"sftp://host/srv/My", "sftp://host/srv/My%20Photos/", []string{"My%20Photos"}},
		{"sftp://ho", "sftp://ho", nil},
	}
	for _, c := range cases {
		got, matches := completeLocation(c.in, folders)
		if got != c.want || !slices.Equal(matches, c.matches) {
			t.Errorf("completeLocation(%q) = %q, %q; want %q, %q", c.in, got, matches, c.want, c.matches)
		}
	}
	if got := commonPrefix("Älbum", "Ältere"); got != "Äl" {
		t.Errorf("commonPrefix = %q", got)
	}
	if got := commonPrefix("ä", "å"); got != "" {
		t.Errorf("commonPrefix split a rune: %q", got)
	}
}
