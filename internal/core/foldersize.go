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

type folderScan struct {
	state      FolderSizeState
	size       int64
	cancel     context.CancelFunc
	away       Timer
	generation uint64
}

// forgetFolderSize drops a Folder's cached or in-flight size scan so the next
// listing starts a fresh measurement. Operations call this after changing the
// contents of the current Folder.
func (e *Explorer) forgetFolderSize(folder string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if scan, ok := e.scans[folder]; ok {
		if scan.away != nil {
			scan.away.Stop()
		}
		scan.cancel()
		delete(e.scans, folder)
	}
}

// applyFolderSizeNavigation starts a scan for the Folder being shown and gives
// the Folder left behind its grace period. It runs after a successful listing
// so it never duplicates the navigation logic in runList.
func (e *Explorer) applyFolderSizeNavigation(oldFolder, newFolder string, ctx context.Context) {
	e.mu.Lock()
	if oldFolder != "" && oldFolder != newFolder {
		e.scheduleAwayLocked(oldFolder)
	}
	if newFolder != "" {
		scan, ok := e.scans[newFolder]
		if !ok {
			e.startScanLocked(newFolder, ctx)
		} else {
			if scan.away != nil {
				scan.away.Stop()
				scan.away = nil
			}
			if scan.state == FolderSizeCancelled {
				e.startScanLocked(newFolder, ctx)
			}
		}
	}
	e.mu.Unlock()
	e.publishCurrentStatus()
}

func (e *Explorer) startScanLocked(folder string, ctx context.Context) {
	e.scanGen++
	generation := e.scanGen
	scanCtx, cancel := context.WithCancel(ctx)
	e.scans[folder] = &folderScan{
		state:      FolderSizeCalculating,
		cancel:     cancel,
		generation: generation,
	}
	go e.scanFolderSize(scanCtx, folder, generation)
}

func (e *Explorer) scheduleAwayLocked(folder string) {
	scan, ok := e.scans[folder]
	if !ok || scan.state != FolderSizeCalculating || scan.away != nil {
		return
	}
	scan.away = e.clock.AfterFunc(e.grace, func() { e.cancelFolderSize(folder, scan.generation) })
}

func (e *Explorer) cancelFolderSize(folder string, generation uint64) {
	e.mu.Lock()
	scan, ok := e.scans[folder]
	if !ok || scan.generation != generation || scan.state != FolderSizeCalculating {
		e.mu.Unlock()
		return
	}
	scan.away = nil
	scan.cancel()
	scan.state = FolderSizeCancelled
	scan.size = 0
	e.mu.Unlock()
	e.publishStatusFor(folder)
}

func (e *Explorer) scanFolderSize(ctx context.Context, folder string, generation uint64) {
	size, err := folderSize(ctx, e.files, folder)

	e.mu.Lock()
	scan, ok := e.scans[folder]
	if !ok || scan.generation != generation {
		e.mu.Unlock()
		return
	}
	if scan.away != nil {
		scan.away.Stop()
		scan.away = nil
	}
	if err != nil || ctx.Err() != nil {
		scan.cancel()
		scan.state = FolderSizeCancelled
		scan.size = 0
	} else {
		scan.state = FolderSizeReady
		scan.size = size
	}
	e.mu.Unlock()
	e.publishStatusFor(folder)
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
