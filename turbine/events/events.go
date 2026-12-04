package events

import (
	"log/slog"
	"reflect"
	"sync"
)

type Event struct {
	Name    string
	Payload map[string]any
}

type Listener func(event Event) error

type Dispatcher struct {
	mu        sync.RWMutex
	listeners map[string][]Listener
	logger    *slog.Logger
}

func New(logger *slog.Logger) *Dispatcher {
	return &Dispatcher{
		listeners: make(map[string][]Listener),
		logger:    logger,
	}
}

func (d *Dispatcher) Listen(event string, listener Listener) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.listeners[event] = append(d.listeners[event], listener)
}

func (d *Dispatcher) Dispatch(event Event) {
	d.mu.RLock()
	listeners := d.listeners[event.Name]
	d.mu.RUnlock()

	if len(listeners) == 0 {
		return
	}

	for _, listener := range listeners {
		func(l Listener) {
			defer func() {
				if rec := recover(); rec != nil {
					if d.logger != nil {
						d.logger.Error("event listener panic",
							"event", event.Name,
							"recover", rec,
						)
					}
				}
			}()
			if err := l(event); err != nil && d.logger != nil {
				d.logger.Error("event listener error",
					"event", event.Name,
					"error", err,
				)
			}
		}(listener)
	}
}

// Remove deletes the first listener registered for event whose function
// pointer matches target. Two closures created from the same function literal
// share a pointer, so prefer Flush when removing groups of listeners.
func (d *Dispatcher) Remove(event string, target Listener) {
	d.mu.Lock()
	defer d.mu.Unlock()

	listeners := d.listeners[event]
	for i, l := range listeners {
		if reflect.ValueOf(l).Pointer() == reflect.ValueOf(target).Pointer() {
			d.listeners[event] = append(listeners[:i], listeners[i+1:]...)
			return
		}
	}
}

func (d *Dispatcher) HasListeners(event string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.listeners[event]) > 0
}

func (d *Dispatcher) Flush(event string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.listeners, event)
}
