package gtkui

// #cgo pkg-config: gio-2.0
// #include <gio/gio.h>
// #include <stdint.h>
// #include <stdlib.h>
//
// /* The GObject pointer arrives as a uintptr from gotk4; converting it here
//    rather than through unsafe.Pointer in Go keeps go vet quiet. gotk4 holds
//    a reference for as long as the *gio.File is alive. */
// static GFile *proto_gfile(uintptr_t p) { return (GFile *)p; }
//
// /* gotk4 does not generate g_file_copy/g_file_move (they take a progress
//    callback), so the prototype calls them directly with no progress. */
// static char *proto_copy(GFile *src, GFile *dst, int move) {
//   GError *err = NULL;
//   gboolean ok = move
//     ? g_file_move(src, dst, G_FILE_COPY_NOFOLLOW_SYMLINKS | G_FILE_COPY_ALL_METADATA, NULL, NULL, NULL, &err)
//     : g_file_copy(src, dst, G_FILE_COPY_NOFOLLOW_SYMLINKS | G_FILE_COPY_ALL_METADATA, NULL, NULL, NULL, &err);
//   if (ok) return NULL;
//   char *msg = g_strdup_printf("%d:%s", err->code, err->message);
//   g_error_free(err);
//   return msg;
// }
import "C"

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/diamondburned/gotk4/pkg/core/gerror"
	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"

	"github.com/jvaltteri/photo-explorer/internal/core"
)

// gioFS is a core.FileSystem adapter backed by GIO. With root "" it serves the
// local filesystem; with root "sftp://user@host" or "davs://host" it serves
// that GVfs mount, and core only sees mount-relative POSIX paths. A path that
// already contains "://" is treated as a foreign URI (an external drop or a
// paste from another app) and is accepted as a copy/move source.
type gioFS struct {
	root string
}

var _ core.FileSystem = (*gioFS)(nil)

const listAttributes = "standard::name,standard::display-name,standard::type,standard::size," +
	"time::modified,time::created,owner::user,unix::mode,access::can-trash," +
	"standard::is-symlink,id::filesystem"

// file maps a core path (or foreign URI) to a GFile.
func (g *gioFS) file(p string) *gio.File {
	if strings.Contains(p, "://") {
		return gio.NewFileForURI(p)
	}
	if g.root == "" {
		return gio.NewFileForPath(p)
	}
	return gio.NewFileForURI(joinURI(g.root, p))
}

// pathOf maps a GFile back to a core path, or its URI if it is foreign.
func (g *gioFS) pathOf(f *gio.File) string {
	if g.root == "" {
		if p := f.Path(); p != "" {
			return p
		}
		return f.URI()
	}
	if p, ok := uriToPath(g.root, f.URI()); ok {
		return p
	}
	return f.URI()
}

// URI is the URI handed to other applications (drag-out, clipboard).
func (g *gioFS) URI(p string) string { return g.file(p).URI() }

func (g *gioFS) describe(location string, info *gio.FileInfo) core.FileInfo {
	fi := core.FileInfo{
		Name:     info.DisplayName(),
		Path:     location,
		IsFolder: info.FileType() == gio.FileTypeDirectory,
		// GIO follows links when typing an Entry, so a link to a Folder
		// is still a Folder; IsSymlink tells size scans not to enter it.
		IsSymlink:  info.IsSymlink(),
		Filesystem: info.AttributeString("id::filesystem"),
		Size:       info.Size(),
		Owner:      info.AttributeString("owner::user"),
	}
	if fi.IsFolder {
		fi.Size = 0
	}
	if t := info.ModificationDateTime(); t != nil {
		fi.Modified = time.UnixMicro(t.ToUnixUsec())
	}
	if info.HasAttribute("time::created") {
		fi.Created = time.Unix(int64(info.AttributeUint64("time::created")), 0)
	}
	if info.HasAttribute("unix::mode") {
		fi.Permissions = modeString(info.AttributeUint32("unix::mode"), fi.IsFolder)
	}
	return fi
}

// modeString formats GIO's unix::mode (a raw st_mode) exactly as the local
// adapter does, by converting it to an fs.FileMode the way os.Stat does and
// using FileMode.String, so setuid, setgid and sticky bits show up too.
// dir marks a folder when a backend reports permission bits without type bits.
func modeString(mode uint32, dir bool) string {
	m := fs.FileMode(mode & 0o777)
	switch mode & syscall.S_IFMT {
	case syscall.S_IFDIR:
		m |= fs.ModeDir
	case syscall.S_IFLNK:
		m |= fs.ModeSymlink
	case syscall.S_IFIFO:
		m |= fs.ModeNamedPipe
	case syscall.S_IFSOCK:
		m |= fs.ModeSocket
	case syscall.S_IFBLK:
		m |= fs.ModeDevice
	case syscall.S_IFCHR:
		m |= fs.ModeDevice | fs.ModeCharDevice
	case 0:
		if dir {
			m |= fs.ModeDir
		}
	}
	if mode&syscall.S_ISUID != 0 {
		m |= fs.ModeSetuid
	}
	if mode&syscall.S_ISGID != 0 {
		m |= fs.ModeSetgid
	}
	if mode&syscall.S_ISVTX != 0 {
		m |= fs.ModeSticky
	}
	return m.String()
}

func (g *gioFS) List(ctx context.Context, folder string) ([]core.FileInfo, error) {
	dir := g.file(folder)
	enum, err := dir.EnumerateChildren(ctx, listAttributes, gio.FileQueryInfoNone)
	if err != nil {
		return nil, fmt.Errorf("list folder %q: %w", folder, err)
	}
	defer enum.Close(context.Background())
	var infos []core.FileInfo
	for {
		info, err := enum.NextFile(ctx)
		if err != nil {
			return nil, fmt.Errorf("list folder %q: %w", folder, err)
		}
		if info == nil {
			return infos, nil
		}
		infos = append(infos, g.describe(g.pathOf(dir.Child(info.Name())), info))
	}
}

func (g *gioFS) Stat(ctx context.Context, p string) (core.FileInfo, error) {
	info, err := g.file(p).QueryInfo(ctx, listAttributes, gio.FileQueryInfoNone)
	if err != nil {
		return core.FileInfo{}, fmt.Errorf("stat Entry %q: %w", p, err)
	}
	return g.describe(p, info), nil
}

func (g *gioFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	stream, err := g.file(p).Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("open Entry %q: %w", p, err)
	}
	return &gioReader{stream: stream}, nil
}

type gioReader struct {
	mu     sync.Mutex
	stream *gio.FileInputStream
	size   int64
	buf    []byte
}

// Read goes through the reader's own buffer. gotk4 hands the slice to C,
// and cgo panics when the caller's slice lives inside a struct that holds
// Go pointers (image/jpeg's decoder buffer does).
func (r *gioReader) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	if r.buf == nil {
		r.buf = make([]byte, 64<<10)
	}
	chunk := r.buf[:min(len(b), len(r.buf))]
	n, err := r.stream.Read(context.Background(), chunk)
	copy(b, chunk[:n])
	if err == nil && n == 0 {
		return 0, io.EOF
	}
	return n, err
}

// ReadAt serialises Seek+Read; GVfs streams are seekable for sftp/dav.
func (r *gioReader) ReadAt(b []byte, off int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.stream.Seek(context.Background(), off, glib.SeekSet); err != nil {
		return 0, err
	}
	total := 0
	for total < len(b) {
		n, err := r.Read(b[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (r *gioReader) Size() int64  { return r.size }
func (r *gioReader) Close() error { return r.stream.Close(context.Background()) }

func (g *gioFS) OpenRandom(ctx context.Context, p string) (core.RandomReader, error) {
	f := g.file(p)
	info, err := f.QueryInfo(ctx, "standard::size,standard::type", gio.FileQueryInfoNone)
	if err != nil {
		return nil, fmt.Errorf("open Entry %q: %w", p, err)
	}
	if info.FileType() == gio.FileTypeDirectory {
		return nil, fmt.Errorf("open Entry %q: is a Folder", p)
	}
	stream, err := f.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("open Entry %q: %w", p, err)
	}
	return &gioReader{stream: stream, size: info.Size()}, nil
}

func (g *gioFS) Mkdir(ctx context.Context, folder, name string) error {
	return g.file(folder).Child(name).MakeDirectory(ctx)
}

func (g *gioFS) Create(ctx context.Context, folder, name string) error {
	out, err := g.file(folder).Child(name).Create(ctx, gio.FileCreateNone)
	if err != nil {
		return err
	}
	return out.Close(ctx)
}

func (g *gioFS) Rename(ctx context.Context, p, newName string) error {
	_, err := g.file(p).SetDisplayName(ctx, newName)
	return err
}

func (g *gioFS) Copy(ctx context.Context, paths []string, destination string) error {
	return g.transfer(ctx, paths, destination, false)
}

func (g *gioFS) Move(ctx context.Context, paths []string, destination string) error {
	return g.transfer(ctx, paths, destination, true)
}

func (g *gioFS) transfer(ctx context.Context, paths []string, destination string, move bool) error {
	dest := g.file(destination)
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		src := g.file(p)
		target := dest.Child(src.Basename())
		if src.Equal(target) {
			return fmt.Errorf("cannot transfer %q onto itself", p)
		}
		if dest.Equal(src) || dest.HasPrefix(src) {
			return fmt.Errorf("cannot transfer %q into itself", p)
		}
		if err := copyTree(ctx, src, target, move); err != nil {
			return fmt.Errorf("transfer %q: %w", p, err)
		}
	}
	return nil
}

// errWouldRecurse is G_IO_ERROR_WOULD_RECURSE / WOULD_MERGE from g_file_*.
const (
	ioErrorWouldRecurse = 25
	ioErrorWouldMerge   = 29
)

// copyTree uses g_file_move/g_file_copy; folders that GIO will not move or
// copy in one call (cross-device, or any folder copy) are recursed in Go.
func copyTree(ctx context.Context, src, dst *gio.File, move bool) error {
	code, err := gfileCopy(src, dst, move)
	if err == nil {
		return nil
	}
	if code != ioErrorWouldRecurse && code != ioErrorWouldMerge {
		return err
	}
	if err := dst.MakeDirectory(ctx); err != nil {
		return err
	}
	enum, err := src.EnumerateChildren(ctx, "standard::name", gio.FileQueryInfoNofollowSymlinks)
	if err != nil {
		return err
	}
	for {
		info, err := enum.NextFile(ctx)
		if err != nil {
			enum.Close(context.Background())
			return err
		}
		if info == nil {
			break
		}
		if err := copyTree(ctx, src.Child(info.Name()), dst.Child(info.Name()), move); err != nil {
			enum.Close(context.Background())
			return err
		}
	}
	enum.Close(context.Background())
	if move {
		return src.Delete(ctx)
	}
	return nil
}

func gfileCopy(src, dst *gio.File, move bool) (int, error) {
	m := C.int(0)
	if move {
		m = 1
	}
	msg := C.proto_copy(gfilePtr(src), gfilePtr(dst), m)
	runtime.KeepAlive(src)
	runtime.KeepAlive(dst)
	if msg == nil {
		return 0, nil
	}
	defer C.g_free(C.gpointer(msg))
	s := C.GoString(msg)
	var code int
	fmt.Sscanf(s, "%d:", &code)
	return code, errors.New(s[strings.Index(s, ":")+1:])
}

func gfilePtr(f *gio.File) *C.GFile {
	return C.proto_gfile(C.uintptr_t(coreglib.InternObject(f).Native()))
}

func (g *gioFS) TrashAvailable(ctx context.Context, p string) (bool, error) {
	info, err := g.file(p).QueryInfo(ctx, "access::can-trash", gio.FileQueryInfoNone)
	if err != nil {
		return false, err
	}
	return info.AttributeBoolean("access::can-trash"), nil
}

// Trash goes through g_file_trash, which works for local files (XDG trash,
// including per-volume .Trash-$uid) and for GVfs backends that support it.
func (g *gioFS) Trash(ctx context.Context, paths []string) error {
	for _, p := range paths {
		if err := g.file(p).Trash(ctx); err != nil {
			return fmt.Errorf("trash %q: %w", p, err)
		}
	}
	return nil
}

func (g *gioFS) Delete(ctx context.Context, p string) error {
	return deleteTree(ctx, g.file(p))
}

func deleteTree(ctx context.Context, f *gio.File) error {
	if f.QueryFileType(ctx, gio.FileQueryInfoNofollowSymlinks) == gio.FileTypeDirectory {
		enum, err := f.EnumerateChildren(ctx, "standard::name", gio.FileQueryInfoNofollowSymlinks)
		if err != nil {
			return err
		}
		defer enum.Close(context.Background())
		for {
			info, err := enum.NextFile(ctx)
			if err != nil {
				return err
			}
			if info == nil {
				break
			}
			if err := deleteTree(ctx, f.Child(info.Name())); err != nil {
				return err
			}
		}
	}
	return f.Delete(ctx)
}

// isPermissionDenied reports G_IO_ERROR_PERMISSION_DENIED, which listing a
// Folder the user may not read returns.
func isPermissionDenied(err error) bool {
	var gerr *gerror.GError
	return errors.As(err, &gerr) && gerr.Quark() == uint32(gio.IOErrorQuark()) &&
		gerr.ErrorCode() == int(gio.IOErrorPermissionDenied)
}

// isNotMounted reports G_IO_ERROR_NOT_MOUNTED, which GVfs returns for an
// sftp:// or davs:// URI until g_file_mount_enclosing_volume has run.
func isNotMounted(err error) bool {
	var gerr *gerror.GError
	return errors.As(err, &gerr) && gerr.ErrorCode() == int(gio.IOErrorNotMounted)
}
