package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/store"
)

const (
	sessionCookie   = "tactly_session"
	sessionLifetime = 30 * 24 * time.Hour
	authKey         = "auth"
	maxFailures     = 10
	failureWindow   = 15 * time.Minute
)

// Auth implements single-user password login for the self-hosted server.
type Auth struct {
	store *store.Store
	// TrustProxy honours X-Forwarded-For / X-Forwarded-Proto.
	TrustProxy bool

	mu       sync.Mutex
	state    authState
	loadedAt time.Time
	failures map[string][]time.Time
}

// refresh reloads the persisted state (at most every few seconds) so changes
// made by `tactly-server reset-password` apply without a restart. Callers
// must hold a.mu.
func (a *Auth) refresh(ctx context.Context, force bool) {
	if !force && time.Since(a.loadedAt) < 5*time.Second {
		return
	}
	var state authState
	if found, err := a.store.GetJSON(ctx, authKey, &state); err == nil && found {
		if state.Sessions == nil {
			state.Sessions = map[string]int64{}
		}
		a.state = state
	}
	a.loadedAt = time.Now()
}

type authState struct {
	PasswordHash string           `json:"passwordHash"`
	Sessions     map[string]int64 `json:"sessions"` // sha256(token) -> expiry (unix)
}

// NewAuth loads auth state. When password is non-empty it replaces the stored
// password. When no password exists at all, a random one is generated and
// returned so the caller can print it once.
func NewAuth(ctx context.Context, s *store.Store, password string) (*Auth, string, error) {
	a := &Auth{store: s, failures: map[string][]time.Time{}}
	if _, err := s.GetJSON(ctx, authKey, &a.state); err != nil {
		return nil, "", err
	}
	if a.state.Sessions == nil {
		a.state.Sessions = map[string]int64{}
	}
	generated := ""
	switch {
	case password != "":
		if !a.passwordMatches(password) {
			if err := a.setPassword(password); err != nil {
				return nil, "", err
			}
			a.state.Sessions = map[string]int64{}
		}
	case a.state.PasswordHash == "":
		generated = randomToken(12)
		if err := a.setPassword(generated); err != nil {
			return nil, "", err
		}
	}
	a.pruneSessions()
	return a, generated, s.PutJSON(ctx, authKey, a.state)
}

// ResetPassword sets a new password and signs out all sessions.
func ResetPassword(ctx context.Context, s *store.Store, password string) error {
	a := &Auth{store: s}
	if _, err := s.GetJSON(ctx, authKey, &a.state); err != nil {
		return err
	}
	if err := a.setPassword(password); err != nil {
		return err
	}
	a.state.Sessions = map[string]int64{}
	return s.PutJSON(ctx, authKey, a.state)
}

func (a *Auth) setPassword(password string) error {
	if len([]rune(password)) < 8 {
		return apperr.Invalid("password", "the password must have at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return apperr.Wrap(apperr.Internal, err)
	}
	a.state.PasswordHash = string(hash)
	return nil
}

func (a *Auth) passwordMatches(password string) bool {
	return a.state.PasswordHash != "" && bcrypt.CompareHashAndPassword([]byte(a.state.PasswordHash), []byte(password)) == nil
}

func randomToken(size int) string {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buffer)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (a *Auth) pruneSessions() {
	now := time.Now().Unix()
	for key, expiry := range a.state.Sessions {
		if expiry < now {
			delete(a.state.Sessions, key)
		}
	}
}

func (a *Auth) clientIP(r *http.Request) string {
	if a.TrustProxy {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			return strings.TrimSpace(strings.Split(forwarded, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *Auth) secure(r *http.Request) bool {
	return r.TLS != nil || (a.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
}

func (a *Auth) authenticated(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	key := hashToken(cookie.Value)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh(r.Context(), false)
	expiry, ok := a.state.Sessions[key]
	if !ok {
		return false
	}
	return expiry >= time.Now().Unix()
}

func (a *Auth) require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.authenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": apperr.New(apperr.Unauthenticated)})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *Auth) tooManyFailures(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	cutoff := time.Now().Add(-failureWindow)
	recent := a.failures[ip][:0]
	for _, at := range a.failures[ip] {
		if at.After(cutoff) {
			recent = append(recent, at)
		}
	}
	a.failures[ip] = recent
	return len(recent) >= maxFailures
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Tactly") != "1" {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": apperr.New(apperr.Forbidden)})
		return
	}
	ip := a.clientIP(r)
	if a.tooManyFailures(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": apperr.New(apperr.TooManyRequests)})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decode(w, r, smallBody, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": apperr.As(err)})
		return
	}
	a.mu.Lock()
	a.refresh(r.Context(), true)
	ok := a.passwordMatches(body.Password)
	if !ok {
		a.failures[ip] = append(a.failures[ip], time.Now())
		a.mu.Unlock()
		time.Sleep(400 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": apperr.Newf(apperr.Unauthenticated, "incorrect password")})
		return
	}
	token := randomToken(32)
	a.pruneSessions()
	a.state.Sessions[hashToken(token)] = time.Now().Add(sessionLifetime).Unix()
	state := a.state
	a.mu.Unlock()
	if err := a.store.PutJSON(r.Context(), authKey, state); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": apperr.As(err)})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: a.secure(r), MaxAge: int(sessionLifetime.Seconds()),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.mu.Lock()
		a.refresh(r.Context(), true)
		delete(a.state.Sessions, hashToken(cookie.Value))
		state := a.state
		a.mu.Unlock()
		_ = a.store.PutJSON(r.Context(), authKey, state)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, MaxAge: -1, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}
