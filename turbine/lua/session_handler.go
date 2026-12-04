package lua

import (
	"net/http"
	"strings"
	"time"

	"github.com/memran/turbine/turbine/auth"
)

const sessionCookieName = "session_token"

type SessionHandler struct {
	driver   string
	mgr      *auth.Manager
	secure   bool
	sameSite http.SameSite
}

// NewSessionHandler creates the session cookie helper. sameSite is optional for
// backwards compatibility; it defaults to Lax.
func NewSessionHandler(driver string, mgr *auth.Manager, secure bool, sameSite ...http.SameSite) *SessionHandler {
	mode := http.SameSiteLaxMode
	if len(sameSite) > 0 {
		mode = sameSite[0]
	}
	// Browsers reject SameSite=None cookies that are not Secure.
	if mode == http.SameSiteNoneMode {
		secure = true
	}
	return &SessionHandler{driver: driver, mgr: mgr, secure: secure, sameSite: mode}
}

// ParseSameSite maps the configuration string to net/http's cookie mode.
func ParseSameSite(value string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	case "default":
		return http.SameSiteDefaultMode
	default:
		return http.SameSiteLaxMode
	}
}

func (h *SessionHandler) Load(r *http.Request) (string, *auth.Session, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return "", nil, nil
	}
	token := cookie.Value

	switch h.driver {
	case "cookie":
		session, err := h.mgr.ParseSessionToken(token)
		if err != nil {
			return "", nil, nil
		}
		return token, session, nil
	default:
		session, err := h.mgr.GetSession(token)
		if err != nil {
			return "", nil, nil
		}
		return token, session, nil
	}
}

func (h *SessionHandler) Save(token string, session *auth.Session) (string, *http.Cookie, error) {
	switch h.driver {
	case "cookie":
		newToken, err := h.mgr.GenerateSessionToken(session.UserID, session.Email, session.Roles, session.Metadata)
		if err != nil {
			return "", nil, err
		}
		return newToken, h.sessionCookie(newToken, h.mgr.Expiration()), nil
	default:
		if err := h.mgr.SaveSession(token, session); err != nil {
			return "", nil, err
		}
		return "", nil, nil
	}
}

func (h *SessionHandler) NewSession(userID, email string, roles []string) (string, *auth.Session, error) {
	session, token, err := h.mgr.CreateSession(userID, email, roles)
	if err != nil {
		return "", nil, err
	}
	return token, session, nil
}

func (h *SessionHandler) ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: h.sameSite,
	}
}

func (h *SessionHandler) sessionCookie(token string, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: h.sameSite,
	}
}
