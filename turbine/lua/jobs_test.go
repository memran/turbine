package lua

import (
	"os"
	"path/filepath"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

// Job modules are re-executed in the worker state so module-level locals used
// by handle() stay available as upvalues. Extracting only the proto dropped
// them, making any local helper nil at runtime.
func TestJobHandlerKeepsUpvalues(t *testing.T) {
	dir := t.TempDir()
	source := `
local prefix = "upvalue-"
local Job = {}

function Job.handle(payload)
    _G.__job_result = prefix .. payload.name
end

return Job
`
	if err := os.WriteFile(filepath.Join(dir, "UpvalueJob.lua"), []byte(source), 0o644); err != nil {
		t.Fatalf("write job: %v", err)
	}

	eng := New(dir, "", 2)
	if err := eng.Init(); err != nil {
		t.Fatalf("engine init: %v", err)
	}
	defer eng.Close()

	if err := DiscoverJobs(eng, dir); err != nil {
		t.Fatalf("discover jobs: %v", err)
	}

	ls := eng.Pool().Get()
	defer eng.Pool().Put(ls)

	if err := RunJobHandler(ls, "UpvalueJob", []byte(`{"name":"demo"}`)); err != nil {
		t.Fatalf("run job: %v", err)
	}

	got := lua.LVAsString(ls.GetGlobal("__job_result"))
	if got != "upvalue-demo" {
		t.Fatalf("job result = %q, want %q", got, "upvalue-demo")
	}
}
