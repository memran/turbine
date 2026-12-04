package migration

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/memran/turbine/turbine/database"
	lua "github.com/yuin/gopher-lua"
)

type SeederProgress struct {
	Name  string
	Index int
	Total int
	Error error
}

type SeederService struct {
	engine     *database.Engine
	dir        string
	logger     *slog.Logger
	OnProgress func(SeederProgress)
}

func NewSeederService(engine *database.Engine, dir string, logger *slog.Logger) *SeederService {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &SeederService{
		engine: engine,
		dir:    dir,
		logger: logger,
	}
}

func (s *SeederService) injectExecute(ls *lua.LState) {
	ls.SetGlobal("execute", ls.NewFunction(func(ls *lua.LState) int {
		query := ls.CheckString(1)
		args := []any{}
		for i := 2; i <= ls.GetTop(); i++ {
			args = append(args, ls.Get(i).String())
		}
		_, err := s.engine.Exec(query, args...)
		if err != nil {
			ls.RaiseError("execute failed: %v", err)
		}
		return 0
	}))
}

func (s *SeederService) Run(ctx context.Context, name string) error {
	ls := lua.NewState()
	defer ls.Close()

	s.injectExecute(ls)

	files, err := filepath.Glob(filepath.Join(s.dir, "*.lua"))
	if err != nil {
		return err
	}

	for _, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".lua")
		if !strings.EqualFold(base, name) {
			continue
		}

		if err := ls.DoFile(f); err != nil {
			return fmt.Errorf("failed to run seeder %s: %w", f, err)
		}

		tbl := ls.Get(-1)
		if tbl.Type() != lua.LTTable {
			return fmt.Errorf("seeder %s must return a table", f)
		}

		lt := tbl.(*lua.LTable)
		runFn := lt.RawGetString("run")
		if runFn.Type() != lua.LTFunction {
			return fmt.Errorf("seeder %s has no run function", f)
		}

		ls.Push(runFn)
		if err := ls.PCall(0, 0, nil); err != nil {
			return fmt.Errorf("seeder %s failed: %w", f, err)
		}
		return nil
	}

	return fmt.Errorf("seeder %s not found", name)
}

func (s *SeederService) RunAll(ctx context.Context) error {
	files, err := filepath.Glob(filepath.Join(s.dir, "*.lua"))
	if err != nil {
		return err
	}

	for i, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".lua")

		if s.OnProgress != nil {
			s.OnProgress(SeederProgress{Name: base, Index: i, Total: len(files)})
		}

		ls := lua.NewState()
		s.injectExecute(ls)
		func() {
			defer ls.Close()

			if err := ls.DoFile(f); err != nil {
				s.logger.Error("failed to load seeder", "file", f, "error", err)
				if s.OnProgress != nil {
					s.OnProgress(SeederProgress{Name: base, Index: i, Total: len(files), Error: err})
				}
				return
			}

			tbl := ls.Get(-1)
			if tbl.Type() != lua.LTTable {
				return
			}

			lt := tbl.(*lua.LTable)
			runFn := lt.RawGetString("run")
			if runFn.Type() != lua.LTFunction {
				return
			}

			ls.Push(runFn)
			if err := ls.PCall(0, 0, nil); err != nil {
				s.logger.Error("seeder failed", "file", f, "error", err)
				if s.OnProgress != nil {
					s.OnProgress(SeederProgress{Name: base, Index: i, Total: len(files), Error: err})
				}
			}
		}()
	}
	return nil
}
