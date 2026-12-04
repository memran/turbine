package lua

import (
	"net/http"
	"testing"

	"github.com/memran/turbine/turbine/auth"
)

func TestSessionCookieSameSiteConfiguration(t *testing.T) {
	mgr := auth.New("secret", 3600, nil)

	lax := NewSessionHandler("cookie", mgr, false)
	if c := lax.ClearCookie(); c.SameSite != http.SameSiteLaxMode || c.Secure {
		t.Fatalf("default cookie = SameSite %v Secure %v", c.SameSite, c.Secure)
	}

	strict := NewSessionHandler("cookie", mgr, false, http.SameSiteStrictMode)
	if c := strict.ClearCookie(); c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("strict cookie SameSite = %v", c.SameSite)
	}

	// SameSite=None is meaningless without Secure; the handler must force it.
	none := NewSessionHandler("cookie", mgr, false, http.SameSiteNoneMode)
	if c := none.ClearCookie(); c.SameSite != http.SameSiteNoneMode || !c.Secure {
		t.Fatalf("none cookie = SameSite %v Secure %v", c.SameSite, c.Secure)
	}
}

func TestParseSameSite(t *testing.T) {
	cases := map[string]http.SameSite{
		"":        http.SameSiteLaxMode,
		"lax":     http.SameSiteLaxMode,
		"STRICT":  http.SameSiteStrictMode,
		"none":    http.SameSiteNoneMode,
		"default": http.SameSiteDefaultMode,
	}
	for input, want := range cases {
		if got := ParseSameSite(input); got != want {
			t.Fatalf("ParseSameSite(%q) = %v, want %v", input, got, want)
		}
	}
}
