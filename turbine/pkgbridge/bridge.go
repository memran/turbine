// Package pkgbridge registers Lua modules implemented by in-process Go code.
// Plugins run with full process privileges, so only load trusted packages;
// there is no sandbox between a plugin and the host application.
package pkgbridge

import (
	"fmt"
	"log/slog"
	"sync"

	lua "github.com/yuin/gopher-lua"
)

type ModuleRegistration struct {
	Name   string
	Loader lua.LGFunction
}

type Manager struct {
	mu      sync.Mutex
	modules []ModuleRegistration
	logger  *slog.Logger
}

func New(logger *slog.Logger) *Manager {
	return &Manager{
		logger: logger,
	}
}

func (m *Manager) Register(mod ModuleRegistration) {
	if mod.Name == "" || mod.Loader == nil {
		if m.logger != nil {
			m.logger.Warn("ignoring invalid package module", "name", mod.Name)
		}
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Registering the same name twice replaces the loader instead of leaving
	// duplicate preload entries (the last registration wins).
	for i := range m.modules {
		if m.modules[i].Name == mod.Name {
			m.modules[i] = mod
			if m.logger != nil {
				m.logger.Info("package module replaced", "name", mod.Name)
			}
			return
		}
	}
	m.modules = append(m.modules, mod)
	if m.logger != nil {
		m.logger.Info("package module registered", "name", mod.Name)
	}
}

func (m *Manager) RegisterMany(mods []ModuleRegistration) {
	for _, mod := range mods {
		m.Register(mod)
	}
}

func (m *Manager) ApplyToEngine(eng interface {
	RegisterModule(name string, fn lua.LGFunction)
}) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, mod := range m.modules {
		eng.RegisterModule(mod.Name, mod.Loader)
		if m.logger != nil {
			m.logger.Debug("lua module loaded from package", "name", mod.Name)
		}
	}
}

func (m *Manager) Modules() []ModuleRegistration {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]ModuleRegistration, len(m.modules))
	copy(result, m.modules)
	return result
}

type ExternalLoader interface {
	TurbineModules() []ModuleRegistration
}

func LoadFromPackage(pkg any) ([]ModuleRegistration, error) {
	loader, ok := pkg.(ExternalLoader)
	if !ok {
		return nil, fmt.Errorf("package does not implement ExternalLoader")
	}
	return loader.TurbineModules(), nil
}
