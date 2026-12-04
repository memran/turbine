package lua

import (
	"log/slog"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/memran/go-consolekit/console"
)

// reloadDebounce collapses the burst of write/rename events emitted for one
// save into a single reload.
const reloadDebounce = 250 * time.Millisecond

type Watcher struct {
	watcher *fsnotify.Watcher
	logger  *slog.Logger
	done    chan struct{}
}

func NewWatcher(logger *slog.Logger) *Watcher {
	return &Watcher{
		logger: logger,
		done:   make(chan struct{}),
	}
}

func (w *Watcher) Watch(dir string, ext string, onChange func(path string)) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		if w.logger != nil {
			w.logger.Warn("hot reload watcher not available", "error", err)
		}
		return
	}
	w.watcher = watcher

	if err := watcher.Add(dir); err != nil {
		if w.logger != nil {
			w.logger.Warn("hot reload cannot watch directory", "dir", dir, "error", err)
		}
		return
	}

	if w.logger != nil {
		w.logger.Info("hot reload watching", "dir", dir, "ext", ext)
	}

	go func() {
		defer watcher.Close()

		var timer *time.Timer
		var timerC <-chan time.Time
		var pending string

		schedule := func(path string) {
			pending = path
			if timer == nil {
				timer = time.NewTimer(reloadDebounce)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(reloadDebounce)
			}
			timerC = timer.C
		}

		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}

				if !matchesExt(event.Name, ext) {
					continue
				}

				if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove) != 0 {
					schedule(event.Name)
				}

			case <-timerC:
				timerC = nil
				if onChange != nil && pending != "" {
					onChange(pending)
				}
				pending = ""

			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				if w.logger != nil {
					w.logger.Warn("hot reload watcher error", "error", err)
				}

			case <-w.done:
				if timer != nil {
					timer.Stop()
				}
				return
			}
		}
	}()
}

func (w *Watcher) Close() {
	select {
	case <-w.done:
	default:
		close(w.done)
	}
	if w.watcher != nil {
		w.watcher.Close()
	}
}

func matchesExt(path, ext string) bool {
	return strings.EqualFold(console.File(path).Extension(), ext)
}
