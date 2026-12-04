package lua

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/memran/go-consolekit/console"
)

type LuaFrame struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Function string `json:"function"`
}

type SourceLine struct {
	Number  int    `json:"number"`
	Code    string `json:"code"`
	IsError bool   `json:"is_error"`
}

type LuaErrorDetail struct {
	Message     string       `json:"message"`
	File        string       `json:"file"`
	Line        int          `json:"line"`
	Context     []SourceLine `json:"context"`
	StackFrames []LuaFrame   `json:"stack"`
	RawError    string       `json:"-"`
}

type RequestInfo struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Query  string `json:"query"`
}

var traceLineRe = regexp.MustCompile(`^\s*(.+?):(\d+):\s*(?:in\s+(.+))$`)
var errorLineRe = regexp.MustCompile(`^(.+?):(\d+):\s*(.+)$`)

func ParseLuaError(err error, scriptDir string) *LuaErrorDetail {
	if err == nil {
		return nil
	}

	raw := err.Error()
	detail := &LuaErrorDetail{
		RawError: raw,
		Line:     -1,
	}

	prefixes := []string{
		"lua execution error: ",
		"compile ",
		"execute cached: ",
	}

	for _, p := range prefixes {
		if after, ok := strings.CutPrefix(raw, p); ok {
			raw = after
			break
		}
	}

	lines := strings.Split(raw, "\n")

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line == "stack traceback:" {
			continue
		}

		matches := traceLineRe.FindStringSubmatch(line)
		if len(matches) >= 3 {
			if i == 0 || detail.File == "" {
				detail.File = strings.TrimSpace(matches[1])
				n, err := strconv.Atoi(matches[2])
				if err == nil {
					detail.Line = n
				}
				if len(matches) >= 4 {
					detail.Message = strings.TrimSpace(matches[3])
				}
				continue
			}
			frame := LuaFrame{
				File: strings.TrimSpace(matches[1]),
			}
			n, err := strconv.Atoi(matches[2])
			if err == nil {
				frame.Line = n
			}
			if len(matches) >= 4 {
				frame.Function = strings.TrimSpace(matches[3])
			} else {
				frame.Function = "(main)"
			}
			detail.StackFrames = append(detail.StackFrames, frame)
			continue
		}

		if i == 0 {
			idx := strings.Index(line, ": ")
			if idx > 0 {
				detail.Message = strings.TrimSpace(line[idx+2:])
				fp := line[:idx]
				fileLineParts := strings.SplitN(fp, ":", 2)
				if len(fileLineParts) == 2 {
					detail.File = strings.TrimSpace(fileLineParts[0])
					n, e := strconv.Atoi(strings.TrimSpace(fileLineParts[1]))
					if e == nil {
						detail.Line = n
					}
				}
			}
		}
	}

	if detail.File != "" && detail.Line > 0 {
		fullPath := resolveFilePath(detail.File, scriptDir)
		detail.Context = readSourceContext(fullPath, detail.Line, 5)
	}

	return detail
}

func resolveFilePath(file string, scriptDir string) string {
	if strings.Contains(file, "/") || strings.Contains(file, "\\") {
		return file
	}
	return scriptDir + "/" + file
}

func readSourceContext(path string, errorLine int, contextLines int) []SourceLine {
	if path == "" || errorLine < 1 {
		return nil
	}

	data, err := console.File(path).Read()
	if err != nil {
		return nil
	}

	allLines := strings.Split(data, "\n")
	startLine := errorLine - contextLines
	if startLine < 1 {
		startLine = 1
	}
	endLine := errorLine + contextLines
	if endLine > len(allLines) {
		endLine = len(allLines)
	}

	var result []SourceLine
	for i := startLine - 1; i < endLine && i < len(allLines); i++ {
		ln := i + 1
		result = append(result, SourceLine{
			Number:  ln,
			Code:    allLines[i],
			IsError: ln == errorLine,
		})
	}

	return result
}

func (d *LuaErrorDetail) String() string {
	if d == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d: %s", d.File, d.Line, d.Message)
}

func (d *LuaErrorDetail) StackString() string {
	if d == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s:%d: %s\n", d.File, d.Line, d.Message))
	if len(d.StackFrames) > 0 {
		sb.WriteString("stack traceback:\n")
		for _, f := range d.StackFrames {
			sb.WriteString(fmt.Sprintf("    %s:%d: in %s\n", f.File, f.Line, f.Function))
		}
	}
	return sb.String()
}
