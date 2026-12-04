package lua

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/memran/turbine/turbine/queue"
	lua "github.com/yuin/gopher-lua"
)

type JobDef struct {
	Name        string
	QueueName   string
	MaxAttempts int
	Path        string
	HandleProto *lua.FunctionProto
}

type QueueProvider interface {
	Push(queueName, jobType string, payload []byte, maxAttempts int) error
}

var (
	jobsMu sync.RWMutex
	jobs   = make(map[string]*JobDef)
)

func RegisterJob(def *JobDef) {
	jobsMu.Lock()
	jobs[def.Name] = def
	jobsMu.Unlock()
}

func LookupJob(name string) *JobDef {
	jobsMu.RLock()
	defer jobsMu.RUnlock()
	return jobs[name]
}

func ListJobs() []*JobDef {
	jobsMu.RLock()
	defer jobsMu.RUnlock()
	result := make([]*JobDef, 0, len(jobs))
	for _, def := range jobs {
		result = append(result, def)
	}
	return result
}

func DiscoverJobs(engine *Engine, jobsDir string) error {
	entries, err := os.ReadDir(jobsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("jobs directory not found: %s", jobsDir)
		}
		return fmt.Errorf("reading jobs directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".lua") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".lua")
		path := filepath.Join(jobsDir, entry.Name())

		ls := engine.Pool().Get()
		if err := engine.Pool().ExecuteCached(ls, path); err != nil {
			engine.Pool().Put(ls)
			return fmt.Errorf("job %s: %w", name, err)
		}

		module := ls.Get(-1)
		if module.Type() == lua.LTTable {
			discoverJobFromModule(ls, name, path, module.(*lua.LTable))
		}
		ls.Pop(1)
		engine.Pool().Put(ls)
	}

	return nil
}

func discoverJobFromModule(ls *lua.LState, name, path string, module *lua.LTable) {
	queueName := "default"
	if qFn := module.RawGetString("queue"); qFn.Type() == lua.LTFunction {
		ls.Push(qFn)
		if err := ls.PCall(0, 1, nil); err == nil {
			if v, ok := ls.Get(-1).(lua.LString); ok {
				queueName = string(v)
			}
			ls.Pop(1)
		}
	}

	maxAttempts := 3
	if maFn := module.RawGetString("maxAttempts"); maFn.Type() == lua.LTFunction {
		ls.Push(maFn)
		if err := ls.PCall(0, 1, nil); err == nil {
			if v, ok := ls.Get(-1).(lua.LNumber); ok {
				maxAttempts = int(v)
			}
			ls.Pop(1)
		}
	}

	handleVal := module.RawGetString("handle")
	if handleVal.Type() == lua.LTFunction {
		handleFn := handleVal.(*lua.LFunction)
		RegisterJob(&JobDef{
			Name:        name,
			QueueName:   queueName,
			MaxAttempts: maxAttempts,
			Path:        path,
			HandleProto: handleFn.Proto,
		})
	}
}

func RunJobHandler(ls *lua.LState, jobType string, payload []byte) error {
	jobsMu.RLock()
	def, ok := jobs[jobType]
	jobsMu.RUnlock()

	if !ok {
		return fmt.Errorf("no handler registered for job type '%s'", jobType)
	}

	var payloadVal lua.LValue = ls.NewTable()
	if len(payload) > 0 {
		var goVal any
		if err := json.Unmarshal(payload, &goVal); err == nil {
			payloadVal = goValueToLua(ls, goVal)
		}
	}

	handle, err := moduleHandler(ls, def.Path, def.HandleProto)
	if err != nil {
		return fmt.Errorf("job '%s': %w", jobType, err)
	}

	ls.Push(handle)
	ls.Push(payloadVal)
	if err := ls.PCall(1, lua.MultRet, nil); err != nil {
		return fmt.Errorf("job '%s' handler: %w", jobType, err)
	}

	return nil
}

// moduleHandler returns a module's handle function. When a file path is
// available the module is executed in this state first, so Lua upvalues
// (module-level locals used by handle) survive. The compiled proto is only a
// fallback for programmatically registered handlers.
func moduleHandler(ls *lua.LState, path string, fallback *lua.FunctionProto) (lua.LValue, error) {
	if path == "" {
		if fallback == nil {
			return lua.LNil, fmt.Errorf("handler not found")
		}
		return ls.NewFunctionFromProto(fallback), nil
	}

	proto, err := compileFileCached(path)
	if err != nil {
		return lua.LNil, err
	}
	fn := ls.NewFunctionFromProto(proto)
	ls.Push(fn)
	if err := ls.PCall(0, 1, nil); err != nil {
		return lua.LNil, err
	}
	module := ls.Get(-1)
	ls.Pop(1)

	tbl, ok := module.(*lua.LTable)
	if !ok {
		return lua.LNil, fmt.Errorf("%s must return a table", path)
	}
	handle := tbl.RawGetString("handle")
	if handle.Type() != lua.LTFunction {
		return lua.LNil, fmt.Errorf("%s has no handle() function", path)
	}
	return handle, nil
}

type StorageQueueProvider struct {
	storage queue.Storage
}

func NewStorageQueueProvider(s queue.Storage) *StorageQueueProvider {
	return &StorageQueueProvider{storage: s}
}

func (p *StorageQueueProvider) Push(queueName, jobType string, payload []byte, maxAttempts int) error {
	return p.storage.Push(queue.Job{
		Queue:       queueName,
		Type:        jobType,
		Payload:     payload,
		MaxAttempts: maxAttempts,
	})
}
