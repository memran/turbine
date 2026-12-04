package lua

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/memran/turbine/turbine/events"
	lua "github.com/yuin/gopher-lua"
)

type EventListener struct {
	Name        string
	EventName   string
	Description string
	Path        string
	HandleProto *lua.FunctionProto
}

var (
	listenersMu sync.RWMutex
	listeners   = make(map[string][]*EventListener)
)

func RegisterListener(def *EventListener) {
	listenersMu.Lock()
	existing := listeners[def.EventName]
	for i, l := range existing {
		if l.Name == def.Name {
			existing[i] = def
			listenersMu.Unlock()
			return
		}
	}
	listeners[def.EventName] = append(existing, def)
	listenersMu.Unlock()
}

func LookupListeners(eventName string) []*EventListener {
	listenersMu.RLock()
	defer listenersMu.RUnlock()
	result := make([]*EventListener, len(listeners[eventName]))
	copy(result, listeners[eventName])
	return result
}

func DiscoverListeners(engine *Engine, eventsDir string) error {
	entries, err := os.ReadDir(eventsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("reading events directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".lua") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".lua")
		path := filepath.Join(eventsDir, entry.Name())

		ls := engine.Pool().Get()
		if err := engine.Pool().ExecuteCached(ls, path); err != nil {
			engine.Pool().Put(ls)
			return fmt.Errorf("event %s: %w", name, err)
		}

		module := ls.Get(-1)
		if module.Type() == lua.LTTable {
			discoverListenerFromModule(ls, name, path, module.(*lua.LTable))
		}
		ls.Pop(1)
		engine.Pool().Put(ls)
	}

	return nil
}

func discoverListenerFromModule(ls *lua.LState, name, path string, module *lua.LTable) {
	eventName := lvToStringStatic(module.RawGetString("event"))
	if eventName == "" {
		return
	}

	description := lvToStringStatic(module.RawGetString("description"))

	handleVal := module.RawGetString("handle")
	if handleVal.Type() != lua.LTFunction {
		return
	}
	handleFn := handleVal.(*lua.LFunction)

	RegisterListener(&EventListener{
		Name:        name,
		EventName:   eventName,
		Description: description,
		Path:        path,
		HandleProto: handleFn.Proto,
	})
}

func FireLuaEvent(ls *lua.LState, eventName string, payload lua.LValue) {
	handlers := LookupListeners(eventName)
	if len(handlers) == 0 {
		return
	}

	for _, h := range handlers {
		handle, err := moduleHandler(ls, h.Path, h.HandleProto)
		if err != nil {
			if ls != nil && ls.Context() != nil {
				slog.Default().Error("event listener load error",
					"event", eventName,
					"listener", h.Name,
					"error", err,
				)
			}
			continue
		}
		ls.Push(handle)
		ls.Push(payload)
		if err := ls.PCall(1, 0, nil); err != nil {
			if ls != nil && ls.Context() != nil {
				slog.Default().Error("event listener error",
					"event", eventName,
					"listener", h.Name,
					"error", err,
				)
			}
		}
	}
}

func FireEvent(ls *lua.LState, eventName string, payload lua.LValue, goDispatcher *events.Dispatcher) {
	if goDispatcher != nil {
		goPayload := make(map[string]any)
		if payload.Type() == lua.LTTable {
			jsonData, err := json.Marshal(tblToGoFast(payload.(*lua.LTable)))
			if err == nil {
				json.Unmarshal(jsonData, &goPayload)
			}
		}
		goDispatcher.Dispatch(events.Event{
			Name:    eventName,
			Payload: goPayload,
		})
	}

	FireLuaEvent(ls, eventName, payload)
}
