package library

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"gorm.io/gorm"

	"magpie/internal/core/parsing"
	"magpie/internal/core/storage"
	"magpie/internal/model"
)

type Watcher struct {
	db       *gorm.DB
	scanner  *Scanner
	debounce time.Duration

	mu       sync.Mutex
	fsw      *fsnotify.Watcher
	watched  map[string]struct{}
	libs     []model.Library
	timers   map[string]*time.Timer
	stopOnce sync.Once
	done     chan struct{}
}

func NewWatcher(db *gorm.DB, scanner *Scanner, debounce time.Duration) *Watcher {
	if debounce <= 0 {
		debounce = 2 * time.Second
	}
	return &Watcher{
		db:       db,
		scanner:  scanner,
		debounce: debounce,
		watched:  make(map[string]struct{}),
		timers:   make(map[string]*time.Timer),
		done:     make(chan struct{}),
	}
}

func (w *Watcher) Start(ctx context.Context) error {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	w.mu.Lock()
	w.fsw = fsw
	w.mu.Unlock()

	_ = w.SyncLibraries()

	go func() {
		defer close(w.done)
		for {
			select {
			case <-ctx.Done():
				w.closeInternal()
				return
			case event, ok := <-fsw.Events:
				if !ok {
					return
				}
				w.handleEvent(event)
			case _, ok := <-fsw.Errors:
				if !ok {
					return
				}
			}
		}
	}()
	return nil
}

func (w *Watcher) closeInternal() {
	w.stopOnce.Do(func() {
		w.mu.Lock()
		for k, t := range w.timers {
			t.Stop()
			delete(w.timers, k)
		}
		if w.fsw != nil {
			_ = w.fsw.Close()
		}
		w.mu.Unlock()
	})
}

func (w *Watcher) Stop() {
	w.closeInternal()
	<-w.done
}

// SyncLibraries refreshes watched directories from current DB libraries where Automation != "none".
func (w *Watcher) SyncLibraries() error {
	var libs []model.Library
	if err := w.db.Find(&libs).Error; err != nil {
		return err
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	w.libs = libs
	if w.fsw == nil {
		return nil
	}

	desired := make(map[string]struct{})
	for _, lib := range libs {
		if lib.Automation == "none" || storage.IsRemote(lib) {
			continue
		}
		absRoot, err := filepath.Abs(lib.RootPath)
		if err != nil {
			continue
		}
		if _, err := os.Stat(absRoot); err != nil {
			continue
		}
		_ = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if path != absRoot && shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			desired[path] = struct{}{}
			return nil
		})
	}

	for existing := range w.watched {
		if _, ok := desired[existing]; !ok {
			_ = w.fsw.Remove(existing)
			delete(w.watched, existing)
		}
	}
	for dir := range desired {
		if _, ok := w.watched[dir]; !ok {
			if err := w.fsw.Add(dir); err == nil {
				w.watched[dir] = struct{}{}
			}
		}
	}
	return nil
}

func (w *Watcher) findLibraryForPath(path string) (model.Library, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	targetKey := parsing.NormalizePathKey(path)
	var best model.Library
	bestLen := -1
	for _, lib := range w.libs {
		if lib.Automation == "none" || storage.IsRemote(lib) {
			continue
		}
		absRoot, err := filepath.Abs(lib.RootPath)
		if err != nil {
			continue
		}
		rootKey := parsing.NormalizePathKey(absRoot)
		if targetKey == rootKey || strings.HasPrefix(targetKey, rootKey+"/") {
			if len(rootKey) > bestLen {
				best = lib
				bestLen = len(rootKey)
			}
		}
	}
	return best, bestLen >= 0
}

func (w *Watcher) handleEvent(event fsnotify.Event) {
	absPath, err := filepath.Abs(event.Name)
	if err != nil {
		absPath = filepath.Clean(event.Name)
	}

	if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
		if _, statErr := os.Stat(absPath); os.IsNotExist(statErr) {
			w.handleDelete(absPath)
			return
		}
	}

	if event.Has(fsnotify.Create) || event.Has(fsnotify.Write) {
		w.schedulePath(absPath)
	}
}

func (w *Watcher) handleDelete(absPath string) {
	pathKey := parsing.NormalizePathKey(absPath)
	res := w.db.Where("path_key = ? OR path_key LIKE ?", pathKey, pathKey+"/%").Delete(&model.MediaFile{})
	if res.Error == nil && res.RowsAffected > 0 && w.scanner != nil && w.scanner.emit != nil {
		w.scanner.emit("library:updated", "delete")
	}
}

func (w *Watcher) schedulePath(absPath string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if t, ok := w.timers[absPath]; ok {
		t.Stop()
	}
	w.timers[absPath] = time.AfterFunc(w.debounce, func() {
		w.mu.Lock()
		delete(w.timers, absPath)
		w.mu.Unlock()
		w.processPath(absPath)
	})
}

func (w *Watcher) processPath(absPath string) {
	lib, ok := w.findLibraryForPath(absPath)
	if !ok {
		return
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return
	}

	if info.IsDir() {
		if shouldSkipDir(info.Name()) {
			return
		}
		_ = w.SyncLibraries()
		_ = filepath.WalkDir(absPath, func(p string, d fs.DirEntry, wErr error) error {
			if wErr != nil {
				return nil
			}
			if d.IsDir() {
				if p != absPath && shouldSkipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if fInfo, sErr := d.Info(); sErr == nil && parsing.IsVideoFile(p) {
				_, _, _, _, _ = w.scanner.RegisterOrUpdateFile(lib, p, fInfo.Size())
			}
			return nil
		})
		if w.scanner != nil && w.scanner.emit != nil {
			w.scanner.emit("library:updated", lib.Name)
		}
		return
	}

	if parsing.IsVideoFile(absPath) {
		_, _, _, mf, regErr := w.scanner.RegisterOrUpdateFile(lib, absPath, info.Size())
		if regErr == nil && mf != nil && w.scanner != nil && w.scanner.emit != nil {
			w.scanner.emit("library:updated", lib.Name)
		}
	}
}
