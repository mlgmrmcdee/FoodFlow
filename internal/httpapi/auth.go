package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type identity struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Role  string `json:"role"`
}
type authAPI struct {
	db       *pgxpool.Pool
	mu       sync.Mutex
	window   time.Time
	attempts int
	slots    chan struct{}
	dummy    string
}

func WithAuth(base http.Handler, db *pgxpool.Pool) http.Handler {
	dummy, err := auth.HashPassword("unused-dummy-password")
	if err != nil {
		panic("cannot initialize auth")
	}
	a := &authAPI{db: db, slots: make(chan struct{}, 2), dummy: dummy}
	m := http.NewServeMux()
	m.Handle("/", base)
	a.registerMenu(m)
	a.registerOrders(m)
	a.registerStaffOrders(m)
	m.HandleFunc("POST /api/auth/login", a.login)
	m.HandleFunc("GET /api/auth/me", a.me)
	m.HandleFunc("POST /api/auth/logout", a.logout)
	m.HandleFunc("GET /api/admin/check", func(w http.ResponseWriter, r *http.Request) {
		u, e := a.current(r)
		if e != nil {
			authError(w, e)
			return
		}
		if !auth.Allowed(u.Role, "users.manage") {
			writeJSON(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		writeJSON(w, 200, u)
	})
	return m
}
func authError(w http.ResponseWriter, e error) {
	status := 503
	if errors.Is(e, pgx.ErrNoRows) {
		status = 401
	}
	writeJSON(w, status, map[string]string{"error": "authentication unavailable or required"})
}
func validOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o == "http://127.0.0.1:5173" || o == "http://localhost:5173" || o == "http://127.0.0.1:8080" || o == "http://localhost:8080"
}
func (a *authAPI) allow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.window) >= time.Minute {
		a.window = time.Now()
		a.attempts = 0
	}
	if a.attempts >= 20 {
		return false
	}
	a.attempts++
	return true
}
func (a *authAPI) login(w http.ResponseWriter, r *http.Request) {
	if !validOrigin(r) {
		writeJSON(w, 403, map[string]string{"error": "origin"})
		return
	}
	if !a.allow() {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, 429, map[string]string{"error": "try later"})
		return
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		writeJSON(w, 429, map[string]string{"error": "busy"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || len(in.Login) > 100 || len(in.Password) > 256 {
		writeJSON(w, 400, map[string]string{"error": "invalid input"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var u identity
	var hash string
	e := a.db.QueryRow(ctx, "SELECT id,login,role_code,password_hash FROM users WHERE login=$1 AND active", strings.ToLower(strings.TrimSpace(in.Login))).Scan(&u.ID, &u.Login, &u.Role, &hash)
	if errors.Is(e, pgx.ErrNoRows) {
		auth.VerifyPassword(in.Password, a.dummy)
		authError(w, e)
		return
	}
	if e != nil {
		authError(w, e)
		return
	}
	if !auth.VerifyPassword(in.Password, hash) {
		authError(w, pgx.ErrNoRows)
		return
	}
	token, h, e := auth.NewToken()
	if e != nil {
		authError(w, e)
		return
	}
	tx, e := a.db.Begin(ctx)
	if e != nil {
		authError(w, e)
		return
	}
	defer tx.Rollback(ctx)
	if c, e := r.Cookie("foodflow_session"); e == nil {
		old := auth.TokenHash(c.Value)
		if _, e = tx.Exec(ctx, "UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL", old[:]); e != nil {
			authError(w, e)
			return
		}
	}
	if _, e = tx.Exec(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '8 hours')", h[:], u.ID); e != nil {
		authError(w, e)
		return
	}
	if e = tx.Commit(ctx); e != nil {
		authError(w, e)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "foodflow_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: 28800})
	writeJSON(w, 200, u)
}
func (a *authAPI) current(r *http.Request) (u identity, e error) {
	c, e := r.Cookie("foodflow_session")
	if e != nil || len(c.Value) != 43 {
		return u, pgx.ErrNoRows
	}
	h := auth.TokenHash(c.Value)
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	e = a.db.QueryRow(ctx, "SELECT u.id,u.login,u.role_code FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND u.active", h[:]).Scan(&u.ID, &u.Login, &u.Role)
	return
}
func (a *authAPI) me(w http.ResponseWriter, r *http.Request) {
	u, e := a.current(r)
	if e != nil {
		authError(w, e)
		return
	}
	writeJSON(w, 200, u)
}
func (a *authAPI) logout(w http.ResponseWriter, r *http.Request) {
	if !validOrigin(r) {
		writeJSON(w, 403, map[string]string{"error": "origin"})
		return
	}
	if c, e := r.Cookie("foodflow_session"); e == nil {
		h := auth.TokenHash(c.Value)
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if _, e = a.db.Exec(ctx, "UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL", h[:]); e != nil {
			authError(w, e)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "foodflow_session", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: -1})
	writeJSON(w, 200, map[string]string{"status": "ok"})
}
