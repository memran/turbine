package cli

import (
	"fmt"
	"strings"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine"
	turbinelua "github.com/memran/turbine/turbine/lua"
	lua "github.com/yuin/gopher-lua"
)

func luaValueToString(v lua.LValue) string {
	switch val := v.(type) {
	case lua.LString:
		return string(val)
	case lua.LBool:
		if val {
			return "true"
		}
		return "false"
	case lua.LNumber:
		return fmt.Sprintf("%v", float64(val))
	case *lua.LNilType:
		return "nil"
	default:
		return v.String()
	}
}

func RegisterCommandCommands(app *console.App, cfg *turbine.Config, engine *turbinelua.Engine) {
	app.Command("command:list").
		Description("List all registered commands").
		Handle(func(ctx *console.Context) error {
			cmds := turbinelua.ListCommands()
			if len(cmds) == 0 {
				ctx.Info("No commands registered")
				return nil
			}

			table := ctx.Output().Table().Headers("COMMAND", "DESCRIPTION")
			for _, cmd := range cmds {
				table.Row(cmd.Name, cmd.Description)
			}
			table.Render()
			return nil
		})

	app.Command("command:info").
		Description("Show detailed info for a command").
		Argument("name").
		Required().
		Description("Command name").
		Handle(func(ctx *console.Context) error {
			name := ctx.Arg("name")
			cmds := turbinelua.ListCommands()
			var found *turbinelua.CommandDef
			for _, c := range cmds {
				if c.Name == name {
					found = c
					break
				}
			}
			if found == nil {
				ctx.Error(fmt.Sprintf("Command '%s' not found", name))
				return nil
			}
			ctx.Title(found.Name)
			if found.Description != "" {
				ctx.Line(found.Description)
			}
			ctx.Line("")
			ctx.Info("Usage: turbine command run " + found.Name + " [key=value ...]")
			return nil
		})

	app.Command("command:run").
		Description("Run a registered command").
		Argument("name").
		Required().
		Description("Command name (e.g. admin.create)").
		Handle(func(ctx *console.Context) error {
			name := ctx.Arg("name")

			spinner := ctx.Output().Spinner(fmt.Sprintf("Running %s...", name))
			spinner.Start()

			ls := engine.Pool().Get()
			turbinelua.SetConsoleOnState(ls, ctx)
			defer engine.Pool().Put(ls)

			payload := ls.NewTable()
			for _, arg := range ctx.RemainingArgs() {
				key, value := arg, "true"
				if idx := strings.IndexByte(arg, '='); idx >= 0 {
					key = arg[:idx]
					value = arg[idx+1:]
				}
				payload.RawSetString(key, lua.LString(value))
			}

			result, err := turbinelua.RunCommand(ls, name, payload)
			if err != nil {
				return err
			}

			if result.Type() == lua.LTString {
				spinner.Success(string(result.(lua.LString)))
			} else if result.Type() == lua.LTTable {
				var pairs []string
				result.(*lua.LTable).ForEach(func(k, v lua.LValue) {
					ks := luaValueToString(k)
					vs := luaValueToString(v)
					pairs = append(pairs, fmt.Sprintf("  %s: %s", ks, vs))
				})
				spinner.Success("Done")
				if len(pairs) > 0 {
					ctx.Line(strings.Join(pairs, "\n"))
				}
			} else {
				spinner.Success("Done")
			}

			return nil
		})
}
