package gtkui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jvaltteri/photo-explorer/internal/adapters/localfs"
	"github.com/jvaltteri/photo-explorer/internal/core"
)

// base holds both the test Folders and XDG_DATA_HOME, so g_file_trash uses a
// throwaway home trash on the same device instead of the user's real trash.
// It lives under the user cache dir because GIO refuses to trash on tmpfs
// ("system internal mounts").
var base string

func TestMain(m *testing.M) {
	cache, err := os.UserCacheDir()
	if err != nil {
		panic(err)
	}
	os.MkdirAll(cache, 0o700)
	base, err = os.MkdirTemp(cache, "giofs-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	os.MkdirAll(filepath.Join(base, "data"), 0o700)
	code := m.Run()
	os.RemoveAll(base)
	os.Exit(code)
}

func fixture(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(base, "work")
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(dir, "b.jpg"), []byte("hello world"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "A.txt"), []byte("x"), 0o600))
	must(os.MkdirAll(filepath.Join(dir, "sub", "deep"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "sub", "deep", "c.txt"), []byte("c"), 0o644))
	return dir
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func TestGioFSListThroughExplorer(t *testing.T) {
	dir := fixture(t)
	ctx := context.Background()
	explorer, err := core.NewExplorer(ctx, &gioFS{})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := explorer.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name+":"+string(e.Kind)+":"+e.Metadata.FieldText(core.PermissionsField))
	}
	want := []string{"sub:Folder:drwxr-xr-x", "A.txt:File:-rw-------", "b.jpg:File:-rw-r--r--"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("entries %v, want %v", got, want)
	}
	if entries[2].Size != 11 || entries[2].Metadata.FieldText(core.ModifiedField) == "" {
		t.Errorf("b.jpg size/modified: %+v", entries[2])
	}
}

func TestGioFSCopyMoveFolders(t *testing.T) {
	dir := fixture(t)
	ctx := context.Background()
	fs := &gioFS{}
	dest := filepath.Join(dir, "dest")
	if err := fs.Mkdir(ctx, dir, "dest"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Copy(ctx, []string{filepath.Join(dir, "sub"), filepath.Join(dir, "b.jpg")}, dest); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "sub", "deep", "c.txt")); err != nil || string(b) != "c" {
		t.Fatalf("recursive copy: %q %v", b, err)
	}
	if err := fs.Move(ctx, []string{filepath.Join(dir, "A.txt")}, dest); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(t, dest), ","); got != "A.txt,b.jpg,sub" {
		t.Fatalf("dest = %s", got)
	}
	if err := fs.Move(ctx, []string{filepath.Join(dir, "sub")}, filepath.Join(dir, "sub", "deep")); err == nil {
		t.Fatal("moved a Folder into itself")
	}
	// A foreign file:// URI (as from an external drop) is a valid source.
	if err := fs.Copy(ctx, []string{"file://" + filepath.Join(dest, "b.jpg")}, filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
}

func TestGioFSTrashUsesGFileTrash(t *testing.T) {
	dir := fixture(t)
	ctx := context.Background()
	explorer, err := core.NewExplorer(ctx, &gioFS{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := explorer.Open(ctx, dir); err != nil {
		t.Fatal(err)
	}
	refused := func(string, []string) bool { t.Error("asked for permanent delete"); return false }
	entries, err := explorer.Delete(ctx, []string{filepath.Join(dir, "b.jpg"), filepath.Join(dir, "sub")}, refused)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "A.txt" {
		t.Fatalf("after trash: %+v", entries)
	}
	trash := filepath.Join(base, "data", "Trash")
	if got := names(t, filepath.Join(trash, "files")); !contains(got, "b.jpg") || !contains(got, "sub") {
		t.Fatalf("trash files = %v", got)
	}
	if got := names(t, filepath.Join(trash, "info")); !contains(got, "b.jpg.trashinfo") {
		t.Fatalf("trash info = %v", got)
	}
}

func TestGioFSOpenRandom(t *testing.T) {
	dir := fixture(t)
	r, err := (&gioFS{}).OpenRandom(context.Background(), filepath.Join(dir, "b.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	buf := make([]byte, 5)
	if n, err := r.ReadAt(buf, 6); n != 5 || string(buf) != "world" || err != nil {
		t.Fatalf("ReadAt = %d %q %v", n, buf, err)
	}
	if r.Size() != 11 {
		t.Fatalf("size %d", r.Size())
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// TestGioFSPermissionsMatchLocal compares the Permissions text of both
// adapters for a setgid file and a sticky folder (like /tmp), via Stat and List.
func TestGioFSPermissionsMatchLocal(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	sticky := filepath.Join(dir, "sticky")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o644|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(sticky, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sticky, 0o777|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	gfs, lfs := &gioFS{}, localfs.New()
	want := map[string]string{"f.txt": "grw-r--r--", "sticky": "dtrwxrwxrwx"}
	for name, text := range want {
		p := filepath.Join(dir, name)
		g, err := gfs.Stat(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		l, err := lfs.Stat(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		if g.Permissions != l.Permissions || g.Permissions != text {
			t.Errorf("%s: gio %q, local %q, want %q", name, g.Permissions, l.Permissions, text)
		}
	}
	listed, err := gfs.List(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, fi := range listed {
		if fi.Permissions != want[fi.Name] {
			t.Errorf("List %s = %q, want %q", fi.Name, fi.Permissions, want[fi.Name])
		}
	}
}

// The tree skips logging a Folder the user may not read (ticket 38), so the
// error from listing one must be recognisable; other errors must not be.
func TestGioFSListPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read any folder")
	}
	dir := fixture(t)
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755)
	ctx := context.Background()
	explorer, err := core.NewExplorer(ctx, &gioFS{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := explorer.ChildFolders(ctx, locked); !isPermissionDenied(err) {
		t.Errorf("locked folder: isPermissionDenied(%v) = false", err)
	}
	if _, err := explorer.ChildFolders(ctx, filepath.Join(dir, "missing")); err == nil || isPermissionDenied(err) {
		t.Errorf("missing folder: err %v, want a non-permission error", err)
	}
}

// TestGioFSFolderSizeSkipsLinksAndUnreadableFolders is ticket 40's case: a
// home folder holding a link to / (Wine's z:) and a Folder it cannot read
// must still get a total instead of "—". Root can read a mode-0 Folder, so
// under root the secret is counted; the link assertion applies either way.
func TestGioFSFolderSizeSkipsLinksAndUnreadableFolders(t *testing.T) {
	dir := fixture(t)
	if err := os.Symlink("/", filepath.Join(dir, "z:")); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := []byte("hidden")
	if err := os.WriteFile(filepath.Join(locked, "secret"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	ctx := context.Background()
	explorer, err := core.NewExplorer(ctx, &gioFS{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := explorer.Open(ctx, dir); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for explorer.StatusSummary().FolderSize == core.FolderSizeCalculating && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	status := explorer.StatusSummary()
	// b.jpg (11) + A.txt (1) + sub/deep/c.txt (1); not / and not locked/.
	want := int64(13)
	if os.Geteuid() == 0 {
		// Root bypasses mode 0, so locked/ is readable and its secret counts.
		want += int64(len(secret))
	}
	if status.FolderSize != core.FolderSizeReady || status.Size != want {
		t.Errorf("status = %#v, want ready with %d bytes", status, want)
	}
}
