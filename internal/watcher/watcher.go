// SPDX-License-Identifier: Apache-2.0

package watcher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/md-indexer/internal/service"
	"github.com/rs/zerolog/log"
)

const defaultDebounceDelay = 150 * time.Millisecond

type Watcher struct {
	fsWatcher     *fsnotify.Watcher
	indexer       *service.IndexerService
	dir           string
	debounceDelay time.Duration

	mu      sync.Mutex
	pending map[string]struct{}
	timer   *time.Timer
}

func NewWatcher(dir string, indexer *service.IndexerService) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	w := &Watcher{
		fsWatcher:     fsw,
		indexer:       indexer,
		dir:           dir,
		debounceDelay: defaultDebounceDelay,
		pending:       make(map[string]struct{}),
	}

	if err := w.watchSubtree(dir, false); err != nil {
		_ = fsw.Close()
		return nil, err
	}

	return w, nil
}

// WithDebounceDelay configures the debounce window used to coalesce rapid file events.
func (w *Watcher) WithDebounceDelay(d time.Duration) *Watcher {
	if d > 0 {
		w.debounceDelay = d
	}
	return w
}

// watchSubtree registers root and all non-skipped descendant directories with fsnotify.
// When queueFiles is true (e.g. a directory was newly created at runtime), any Markdown files
// already present in the subtree are queued for indexing.
func (w *Watcher) watchSubtree(root string, queueFiles bool) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != w.dir && service.ShouldSkipPath(path) {
				return filepath.SkipDir
			}
			return w.fsWatcher.Add(path)
		}
		if queueFiles && !service.ShouldSkipPath(path) && strings.HasSuffix(strings.ToLower(path), ".md") {
			w.queuePath(path)
		}
		return nil
	})
}

func (w *Watcher) queuePath(path string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.pending[path] = struct{}{}
	if w.timer == nil {
		w.timer = time.AfterFunc(w.debounceDelay, w.flushPending)
	} else {
		w.timer.Reset(w.debounceDelay)
	}
}

func (w *Watcher) flushPending() {
	w.mu.Lock()
	if len(w.pending) == 0 {
		w.mu.Unlock()
		return
	}
	paths := make([]string, 0, len(w.pending))
	for p := range w.pending {
		paths = append(paths, p)
	}
	w.pending = make(map[string]struct{})
	w.mu.Unlock()

	ctx := context.Background()
	for _, path := range paths {
		if service.ShouldSkipPath(path) || !strings.HasSuffix(strings.ToLower(path), ".md") {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			_ = w.indexer.RemoveFile(ctx, path)
			continue
		}
		_ = w.indexer.IndexFile(ctx, path)
	}
}

func (w *Watcher) Start() {
	for {
		select {
		case event, ok := <-w.fsWatcher.Events:
			if !ok {
				w.flushPending()
				return
			}
			if service.ShouldSkipPath(event.Name) {
				continue
			}

			// If a new directory is created at runtime, dynamically register its subtree.
			if event.Has(fsnotify.Create) {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					log.Info().Str("dir", event.Name).Msg("Watching newly created directory")
					_ = w.watchSubtree(event.Name, true)
					continue
				}
			}

			if !strings.HasSuffix(strings.ToLower(event.Name), ".md") {
				continue
			}

			if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
				log.Debug().Str("event", event.Op.String()).Str("file", event.Name).Msg("Queued file system event")
				w.queuePath(event.Name)
			}
		case err, ok := <-w.fsWatcher.Errors:
			if !ok {
				w.flushPending()
				return
			}
			log.Error().Err(err).Msg("Watcher error")
		}
	}
}

func (w *Watcher) Close() error {
	w.mu.Lock()
	if w.timer != nil {
		w.timer.Stop()
	}
	w.mu.Unlock()
	w.flushPending()
	return w.fsWatcher.Close()
}
