package httpapi

import (
	"context"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
	"github.com/mlgmrmcdee/FoodFlow/internal/database"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAuthIntegration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, e := database.Connect(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	h, e := auth.HashPassword("test-password-123")
	if e != nil {
		t.Fatal(e)
	}
	token, _, e := auth.NewToken()
	if e != nil {
		t.Fatal(e)
	}
	login := "test-" + strings.ToLower(token)
	var id int64
	if e = db.QueryRow(ctx, "INSERT INTO users(login,password_hash,role_code) VALUES($1,$2,'cook') RETURNING id", login, h).Scan(&id); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := db.Exec(context.Background(), "DELETE FROM sessions WHERE user_id=$1", id); e != nil {
			t.Error(e)
		}
		if _, e := db.Exec(context.Background(), "DELETE FROM users WHERE id=$1", id); e != nil {
			t.Error(e)
		}
	}()
	m := WithAuth(NewRouter(db), db)
	call := func(method, path, body, origin string, c *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
		return w
	}
	origin := "http://localhost:5173"
	body := `{"login":"` + login + `","password":"test-password-123"}`
	call("GET", "/api/auth/me", "", "", nil, 401)
	call("POST", "/api/auth/login", body, "http://evil.test", nil, 403)
	call("POST", "/api/auth/login", strings.Replace(body, "test-password-123", "wrong", 1), origin, nil, 401)
	w := call("POST", "/api/auth/login", body, origin, nil, 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie flags")
	}
	c := cookies[0]
	call("GET", "/api/auth/me", "", "", c, 200)
	call("GET", "/api/admin/check", "", "", c, 403)
	call("POST", "/api/auth/logout", "", origin, c, 200)
	call("GET", "/api/auth/me", "", "", c, 401)
	c = call("POST", "/api/auth/login", body, origin, nil, 200).Result().Cookies()[0]
	hash := auth.TokenHash(c.Value)
	if _, e = db.Exec(ctx, "UPDATE sessions SET created_at=now()-interval '2 hours',expires_at=now()-interval '1 hour' WHERE token_hash=$1", hash[:]); e != nil {
		t.Fatal(e)
	}
	call("GET", "/api/auth/me", "", "", c, 401)
}
