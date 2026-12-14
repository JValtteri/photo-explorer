package core

import (
	"context"
	"path"
	"time"
)

// Timer is the handle returned by Clock.AfterFunc.
type Timer interface {
	Stop() bool
}

// Clock supplies the grace-period timer used by Folder size scans. The default
// clock uses time.AfterFunc; tests can supply a manual clock so no wall-clock
// waiting is needed.
type Clock interface {
	AfterFunc(d time.Duration, f func()) Timer
}

type systemClock struct{}

func (systemClock) AfterFunc(d time.Duration, f func()) Timer {
	return time.AfterFunc(d, f)
}

// forgetFolderSize drops a Folder's measured or in-flight child Folder sizes,
// and with them its total, so the next listing measures them anew.
// Operations call this after changing the contents of the current Folder.
func (e *Explorer) forgetFolderSize(folder string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if group, ok := e.childSizes[folder]; ok {
		if group.away != nil {
			group.away.Stop()
		}
		group.cancel()
		delete(e.childSizes, folder)
	}
}

// folderSize sums the sizes of all Files in a Folder and its child Folders,
// reading every location through the FileSystem port, like du -sx:
//
//   - A child Folder that cannot be listed (permission denied, vanished while
//     scanning) is skipped and the rest is still counted. Only a failure to
//     list the measured Folder itself, or cancellation, ends the scan.
//   - Symbolic links are never followed, so links to / or back into the tree
//     (Wine's dosdevices, Steam runtimes) cannot loop or leave the Folder.
//   - Folders on another filesystem than the measured Folder (mount points)
//     are skipped, so network shares and pseudo-filesystems are not walked.
//     When the adapter does not report a filesystem, everything is counted.
//
// Visited paths guard against any remaining cycles.
func folderSize(ctx context.Context, files FileSystem, folder string) (int64, error) {
	root := path.Clean(folder)
	filesystem := ""
	if info, err := files.Stat(ctx, root); err == nil {
		filesystem = info.Filesystem
	}
	var total int64
	visited := make(map[string]bool)
	var visit func(string) error
	visit = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		clean := path.Clean(dir)
		if visited[clean] {
			return nil
		}
		visited[clean] = true
		infos, err := files.List(ctx, clean)
		if err != nil {
			if clean == root || ctx.Err() != nil {
				return err
			}
			return nil
		}
		for _, info := range infos {
			if err := ctx.Err(); err != nil {
				return err
			}
			if info.IsSymlink {
				continue
			}
			if info.IsFolder {
				if filesystem != "" && info.Filesystem != "" && info.Filesystem != filesystem {
					continue
				}
				child := info.Path
				if child == "" {
					child = path.Join(clean, info.Name)
				}
				if err := visit(child); err != nil {
					return err
				}
				continue
			}
			total += info.Size
		}
		return nil
	}
	if err := visit(root); err != nil {
		return 0, err
	}
	return total, nil
}
