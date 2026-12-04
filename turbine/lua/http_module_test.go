package lua

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func TestHTTPGlobalResponseSizeLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 128)))
	}))
	defer ts.Close()

	ls := lua.NewState()
	defer ls.Close()
	ls.SetGlobal("Http", buildHTTPGlobal(ls, 0, 16))

	err := ls.DoString(`Http.get("` + ts.URL + `")`)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected response size error, got %v", err)
	}

	ls2 := lua.NewState()
	defer ls2.Close()
	ls2.SetGlobal("Http", buildHTTPGlobal(ls2, 0, 1024))
	if err := ls2.DoString(`local r = Http.get("` + ts.URL + `"); assert(#r.body == 128)`); err != nil {
		t.Fatalf("request under limit failed: %v", err)
	}
}
