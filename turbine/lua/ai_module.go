package lua

import (
	"github.com/memran/turbine/turbine/ai"
	lua "github.com/yuin/gopher-lua"
)

func buildAIGlobal(ls *lua.LState, gateway *ai.Gateway) *lua.LTable {
	tbl := ls.NewTable()
	if gateway == nil {
		return tbl
	}

	tbl.RawSetString("prompt", ls.NewFunction(func(ls *lua.LState) int {
		system := ls.CheckString(1)
		user := ls.CheckString(2)
		result, err := gateway.Prompt(system, user)
		if err != nil {
			ls.RaiseError("Ai.prompt(): %v", err)
			return 0
		}
		ls.Push(lua.LString(result))
		return 1
	}))

	tbl.RawSetString("chat", ls.NewFunction(func(ls *lua.LState) int {
		msgsTbl := ls.CheckTable(1)
		messages := make([]ai.Message, 0, msgsTbl.Len())
		msgsTbl.ForEach(func(_, v lua.LValue) {
			if v.Type() == lua.LTTable {
				msgTbl := v.(*lua.LTable)
				messages = append(messages, ai.Message{
					Role:    lvToStringStatic(msgTbl.RawGetString("role")),
					Content: lvToStringStatic(msgTbl.RawGetString("content")),
				})
			}
		})

		var opts []ai.ChatOption
		if ls.GetTop() >= 2 {
			optsTbl := ls.CheckTable(2)
			if v := optsTbl.RawGetString("temperature"); v != lua.LNil {
				if n, ok := v.(lua.LNumber); ok {
					opts = append(opts, ai.WithTemperature(float64(n)))
				}
			}
			if v := optsTbl.RawGetString("max_tokens"); v != lua.LNil {
				if n, ok := v.(lua.LNumber); ok {
					opts = append(opts, ai.WithMaxTokens(int(n)))
				}
			}
			if v := optsTbl.RawGetString("model"); v != lua.LNil {
				opts = append(opts, ai.WithModel(lvToStringStatic(v)))
			}
			if v := optsTbl.RawGetString("stream"); v == lua.LTrue {
				opts = append(opts, ai.WithStream())
			}
		}

		resp, err := gateway.Chat(messages, opts...)
		if err != nil {
			ls.RaiseError("Ai.chat(): %v", err)
			return 0
		}

		choices := make([]any, len(resp.Choices))
		for i, c := range resp.Choices {
			choices[i] = map[string]any{
				"index": c.Index,
				"message": map[string]any{
					"role":    c.Message.Role,
					"content": c.Message.Content,
				},
				"finish_reason": c.FinishReason,
			}
		}

		result := map[string]any{
			"id":      resp.ID,
			"object":  resp.Object,
			"created": resp.Created,
			"model":   resp.Model,
			"choices": choices,
			"usage": map[string]any{
				"prompt_tokens":     resp.Usage.PromptTokens,
				"completion_tokens": resp.Usage.CompletionTokens,
				"total_tokens":      resp.Usage.TotalTokens,
			},
		}

		ls.Push(goValueToLua(ls, result))
		return 1
	}))

	return tbl
}
