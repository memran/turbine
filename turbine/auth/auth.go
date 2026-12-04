package auth

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Manager struct {
	secret      string
	issuer      string
	audience    string
	expiration  time.Duration
	sessionRepo SessionRepository
}

type SessionRepository interface {
	Get(token string) (*Session, error)
	Set(token string, session *Session, ttl time.Duration) error
	Delete(token string) error
}

type Session struct {
	UserID    string
	Email     string
	Roles     []string
	Metadata  map[string]any
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Claims struct {
	jwt.RegisteredClaims
	UserID string         `json:"user_id"`
	Email  string         `json:"email"`
	Roles  []string       `json:"roles"`
	Data   map[string]any `json:"data,omitempty"`
}

func New(secret string, expiration time.Duration, repo SessionRepository) *Manager {
	return &Manager{
		secret:      secret,
		expiration:  expiration,
		sessionRepo: repo,
	}
}

// SetTokenIdentity configures the iss/aud claims that issued tokens carry and
// that incoming tokens must match. Empty values disable the corresponding
// check, which keeps tokens from older deployments working until rotated.
func (m *Manager) SetTokenIdentity(issuer, audience string) *Manager {
	m.issuer = issuer
	m.audience = audience
	return m
}

func (m *Manager) Expiration() time.Duration {
	return m.expiration
}

func (m *Manager) GenerateToken(userID, email string, roles []string) (string, error) {
	return m.generateToken(userID, email, roles, nil)
}

func (m *Manager) GenerateSessionToken(userID, email string, roles []string, data map[string]any) (string, error) {
	return m.generateToken(userID, email, roles, data)
}

func (m *Manager) generateToken(userID, email string, roles []string, data map[string]any) (string, error) {
	registered := jwt.RegisteredClaims{
		Subject:   userID,
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.expiration)),
	}
	if m.issuer != "" {
		registered.Issuer = m.issuer
	}
	if m.audience != "" {
		registered.Audience = jwt.ClaimStrings{m.audience}
	}

	claims := &Claims{
		RegisteredClaims: registered,
		UserID:           userID,
		Email:            email,
		Roles:            roles,
		Data:             data,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.secret))
}

func (m *Manager) ValidateToken(tokenStr string) (*Claims, error) {
	claims, err := m.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	return claims, nil
}

func (m *Manager) ParseSessionToken(tokenStr string) (*Session, error) {
	claims, err := m.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	return &Session{
		UserID:    claims.UserID,
		Email:     claims.Email,
		Roles:     claims.Roles,
		Metadata:  claims.Data,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(m.expiration),
	}, nil
}

func (m *Manager) parseToken(tokenStr string) (*Claims, error) {
	opts := make([]jwt.ParserOption, 0, 2)
	if m.issuer != "" {
		opts = append(opts, jwt.WithIssuer(m.issuer))
	}
	if m.audience != "" {
		opts = append(opts, jwt.WithAudience(m.audience))
	}

	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(m.secret), nil
	}, opts...)

	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}

	return claims, nil
}

func (m *Manager) CreateSession(userID, email string, roles []string) (*Session, string, error) {
	token, err := m.GenerateToken(userID, email, roles)
	if err != nil {
		return nil, "", err
	}

	session := &Session{
		UserID:    userID,
		Email:     email,
		Roles:     roles,
		Metadata:  make(map[string]any),
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(m.expiration),
	}

	if m.sessionRepo != nil {
		if err := m.sessionRepo.Set(token, session, m.expiration); err != nil {
			return nil, "", fmt.Errorf("failed to store session: %w", err)
		}
	}

	return session, token, nil
}

func (m *Manager) GetSession(token string) (*Session, error) {
	if m.sessionRepo == nil {
		return nil, fmt.Errorf("session repository not configured")
	}
	return m.sessionRepo.Get(token)
}

func (m *Manager) RevokeSession(token string) error {
	if m.sessionRepo == nil {
		return nil
	}
	return m.sessionRepo.Delete(token)
}

func (m *Manager) SaveSession(token string, session *Session) error {
	if m.sessionRepo == nil {
		return fmt.Errorf("session repository not configured")
	}
	return m.sessionRepo.Set(token, session, m.expiration)
}

// MemorySessionStore is a concurrency-safe, bounded in-memory session store.
type MemorySessionStore struct {
	mu        sync.Mutex
	sessions  map[string]*Session
	max       int
	lastSweep time.Time
}

func NewMemorySessionStore() *MemorySessionStore {
	return &MemorySessionStore{
		sessions:  make(map[string]*Session),
		max:       10000,
		lastSweep: time.Now(),
	}
}

func (s *MemorySessionStore) Get(token string) (*Session, error) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[token]
	if !ok {
		return nil, fmt.Errorf("session not found")
	}
	if now.After(session.ExpiresAt) {
		delete(s.sessions, token)
		return nil, fmt.Errorf("session expired")
	}
	return session, nil
}

func (s *MemorySessionStore) Set(token string, session *Session, ttl time.Duration) error {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sweepLocked(now)
	s.sessions[token] = session
	return nil
}

func (s *MemorySessionStore) Delete(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
	return nil
}

// sweepLocked drops expired sessions and, when the store is full, the oldest
// entries. Without a bound, one session per anonymous visitor is an
// unbounded-memory DoS.
func (s *MemorySessionStore) sweepLocked(now time.Time) {
	if now.Sub(s.lastSweep) < time.Minute && len(s.sessions) < s.max {
		return
	}
	s.lastSweep = now

	for token, session := range s.sessions {
		if now.After(session.ExpiresAt) {
			delete(s.sessions, token)
		}
	}
	if s.max <= 0 || len(s.sessions) < s.max {
		return
	}

	type entry struct {
		token   string
		created time.Time
	}
	entries := make([]entry, 0, len(s.sessions))
	for token, session := range s.sessions {
		entries = append(entries, entry{token: token, created: session.CreatedAt})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].created.Before(entries[j].created)
	})
	// Evict in a batch so we do not sort on every insert once full.
	remove := len(entries) - (s.max * 9 / 10)
	for i := 0; i < remove; i++ {
		delete(s.sessions, entries[i].token)
	}
}
