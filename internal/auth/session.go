package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"cloud/internal/db"
)

const (
	cookieHTTP  = "csid"
	cookieHTTPS = "__Host-csid"
	setupAlph   = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	ErrSetupDone      = errors.New("l'installation initiale est déjà terminée")
	ErrSetupRequired  = errors.New("l'installation initiale n'est pas terminée")
	ErrInvalidSetup   = errors.New("code d'installation incorrect")
	ErrSessionInvalid = errors.New("session absente ou expirée")
)

type Manager struct {
	repo        db.Repository
	provider    Provider
	sessionTTL  time.Duration
	idleTTL     time.Duration
	forceSecure bool

	mu        sync.Mutex
	setupCode string
}

func NewManager(ctx context.Context, repo db.Repository, provider Provider, sessionHours, idleMinutes int, forceSecure bool) (*Manager, error) {
	m := &Manager{
		repo:        repo,
		provider:    provider,
		sessionTTL:  time.Duration(sessionHours) * time.Hour,
		idleTTL:     time.Duration(idleMinutes) * time.Minute,
		forceSecure: forceSecure,
	}
	n, err := repo.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		code, err := generateSetupCode()
		if err != nil {
			return nil, err
		}
		m.setupCode = code
	}
	return m, nil
}

func generateSetupCode() (string, error) {
	var b strings.Builder
	max := big.NewInt(int64(len(setupAlph)))
	for i := 0; i < 12; i++ {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(setupAlph[n.Int64()])
	}
	return b.String(), nil
}

func (m *Manager) SetupPending() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setupCode != ""
}

func (m *Manager) SetupCode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setupCode
}

func (m *Manager) VerifySetupCode(input string) bool {
	m.mu.Lock()
	code := m.setupCode
	m.mu.Unlock()
	if code == "" {
		return false
	}
	clean := func(s string) []byte {
		s = strings.ToUpper(strings.TrimSpace(s))
		var out []byte
		for i := 0; i < len(s); i++ {
			c := s[i]
			if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
				out = append(out, c)
			}
		}
		return out
	}
	a, b := clean(input), clean(code)
	return len(a) == len(b) && subtle.ConstantTimeCompare(a, b) == 1
}

func (m *Manager) CompleteSetup() {
	m.mu.Lock()
	m.setupCode = ""
	m.mu.Unlock()
}

func (m *Manager) Authenticate(ctx context.Context, username, password string) (db.User, error) {
	if m.SetupPending() {
		return db.User{}, ErrSetupRequired
	}
	return m.provider.Authenticate(ctx, username, password)
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) StartSession(ctx context.Context, userID, ip, ua string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	now := time.Now().Unix()
	if len(ua) > 200 {
		ua = ua[:200]
	}
	err := m.repo.CreateSession(ctx, db.Session{
		TokenHash:  HashToken(token),
		UserID:     userID,
		ExpiresAt:  now + int64(m.sessionTTL.Seconds()),
		LastSeenAt: now,
		IP:         ip,
		UserAgent:  ua,
		CreatedAt:  now,
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func (m *Manager) ValidateSession(ctx context.Context, token string, touch bool) (db.User, string, error) {
	if len(token) != 64 {
		return db.User{}, "", ErrSessionInvalid
	}
	hash := HashToken(token)
	s, err := m.repo.GetSession(ctx, hash)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return db.User{}, "", ErrSessionInvalid
		}
		return db.User{}, "", err
	}
	now := time.Now().Unix()
	if now >= s.ExpiresAt || (m.idleTTL > 0 && now-s.LastSeenAt >= int64(m.idleTTL.Seconds())) {
		_ = m.repo.DeleteSession(ctx, hash)
		return db.User{}, "", ErrSessionInvalid
	}
	u, err := m.repo.GetUserByID(ctx, s.UserID)
	if err != nil {
		return db.User{}, "", ErrSessionInvalid
	}
	if touch && now-s.LastSeenAt >= 30 {
		_ = m.repo.TouchSession(ctx, hash, now)
	}
	return u, hash, nil
}

func (m *Manager) EndSession(ctx context.Context, token string) error {
	if len(token) != 64 {
		return nil
	}
	return m.repo.DeleteSession(ctx, HashToken(token))
}

func (m *Manager) Prune(ctx context.Context) error {
	now := time.Now().Unix()
	var idleCutoff int64
	if m.idleTTL > 0 {
		idleCutoff = now - int64(m.idleTTL.Seconds())
	}
	return m.repo.PruneExpiredSessions(ctx, now, idleCutoff)
}

func (m *Manager) CookieName(https bool) string {
	if https || m.forceSecure {
		return cookieHTTPS
	}
	return cookieHTTP
}

func (m *Manager) ReadToken(r *http.Request, https bool) string {
	if https || m.forceSecure {
		if c, err := r.Cookie(cookieHTTPS); err == nil {
			return c.Value
		}
		return ""
	}
	if c, err := r.Cookie(cookieHTTP); err == nil {
		return c.Value
	}
	if c, err := r.Cookie(cookieHTTPS); err == nil {
		return c.Value
	}
	return ""
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string, https bool) {
	secure := https || m.forceSecure
	http.SetCookie(w, &http.Cookie{
		Name:     m.CookieName(https),
		Value:    token,
		Path:     "/",
		MaxAge:   int(m.sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (m *Manager) ClearSessionCookie(w http.ResponseWriter, https bool) {
	secure := https || m.forceSecure
	http.SetCookie(w, &http.Cookie{
		Name:     m.CookieName(https),
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}
