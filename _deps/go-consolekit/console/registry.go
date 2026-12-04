package console

import "fmt"

type Registry struct {
	commands map[string]Command
	ordered  []string
}

func NewRegistry() *Registry {
	return &Registry{
		commands: make(map[string]Command),
	}
}

func (r *Registry) Add(command Command) {
	name := command.Name()
	if _, exists := r.commands[name]; exists {
		panic(fmt.Sprintf("command already registered: %s", name))
	}
	r.commands[name] = command
	r.ordered = append(r.ordered, name)
}

func (r *Registry) Find(name string) (Command, error) {
	cmd, exists := r.commands[name]
	if !exists {
		return nil, &CommandNotFoundError{Name: name}
	}
	return cmd, nil
}

func (r *Registry) All() []Command {
	cmds := make([]Command, 0, len(r.ordered))
	for _, name := range r.ordered {
		if cmd, ok := r.commands[name]; ok {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}
