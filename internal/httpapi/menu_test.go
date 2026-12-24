package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
)

func TestMenuValidation(t *testing.T) {
	if !validCategory(category{Name: "Drinks"}) {
		t.Fatal("valid category rejected")
	}

	for _, name := range []string{
		"", "   ", strings.Repeat("a", 121),
	} {
		if validCategory(category{Name: name}) {
			t.Fatal("invalid category accepted")
		}
	}

	p := product{
		CategoryID: 1,
		Name:       "Coffee",
		PriceMinor: 15000,
	}

	if !validProduct(p) {
		t.Fatal("valid product rejected")
	}

	p.PriceMinor = -1

	if validProduct(p) {
		t.Fatal("negative price accepted")
	}

	p.PriceMinor = 100000001

	if validProduct(p) {
		t.Fatal("excessive price accepted")
	}

	p.PriceMinor = 100
	p.CategoryID = 0

	if validProduct(p) {
		t.Fatal("invalid category accepted")
	}
}

func TestMenuIntegration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")

	if url == "" {
		t.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	db, err := pgxpool.New(ctx, url)

	if err != nil {
		t.Fatal("database initialization failed")
	}

	defer db.Close()

	if db.Ping(ctx) != nil {
		t.Fatal("database unavailable")
	}

	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}

	suffix := token[:16]
	name := "test-menu-" + suffix

	password, err := auth.HashPassword("menu-test-password")
	if err != nil {
		t.Fatal(err)
	}

	var adminID, cookID, categoryID int64

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 5*time.Second,
		)
		defer stop()

		queries := []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM products WHERE category_id=$1", []any{categoryID}},
			{"DELETE FROM categories WHERE id=$1", []any{categoryID}},
			{"DELETE FROM sessions WHERE user_id IN ($1,$2)", []any{adminID, cookID}},
			{"DELETE FROM users WHERE id IN ($1,$2)", []any{adminID, cookID}},
		}

		for _, q := range queries {
			if _, e := db.Exec(cleanup, q.sql, q.args...); e != nil {
				t.Errorf("cleanup failed: %v", e)
			}
		}
	}()

	err = db.QueryRow(ctx, `
        INSERT INTO users(login,password_hash,role_code)
        VALUES($1,$2,'admin') RETURNING id
    `, strings.ToLower(name), password).Scan(&adminID)

	if err != nil {
		t.Fatal(err)
	}

	err = db.QueryRow(ctx, `
        INSERT INTO users(login,password_hash,role_code)
        VALUES($1,$2,'cook') RETURNING id
    `, strings.ToLower(name)+"-cook", password).Scan(&cookID)

	if err != nil {
		t.Fatal(err)
	}

	cookToken, cookHash, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(ctx, `
        INSERT INTO sessions(token_hash,user_id,expires_at)
        VALUES($1,$2,now()+interval '1 hour'),
              ($3,$4,now()+interval '1 hour')
    `, hash[:], adminID, cookHash[:], cookID)

	if err != nil {
		t.Fatal(err)
	}

	h := WithAuth(NewRouter(db), db)

	call := func(method, path, body, cookie, origin string, want int) []byte {
		t.Helper()

		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")

		if cookie != "" {
			r.AddCookie(&http.Cookie{
				Name:  "foodflow_session",
				Value: cookie,
			})
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		if w.Code != want {
			t.Fatalf("%s %s: expected %d, got %d: %s",
				method, path, want, w.Code, w.Body.String())
		}

		t.Logf("PASS %s %s -> %d", method, path, w.Code)
		return w.Body.Bytes()
	}

	origin := "http://localhost:5173"
	body := fmt.Sprintf(`{"name":%q}`, name)

	call("GET", "/api/menu", "", "", "", 200)
	call("GET", "/api/admin/menu", "", "", "", 401)
	call("POST", "/api/admin/categories", body, "", origin, 401)
	call("POST", "/api/admin/categories", body, cookToken, origin, 403)
	call("POST", "/api/admin/categories", body, token, "https://invalid.example", 403)

	data := call("POST", "/api/admin/categories", body, token, origin, 201)

	var c category

	if json.Unmarshal(data, &c) != nil || c.ID <= 0 {
		t.Fatal("invalid category response")
	}

	categoryID = c.ID

	call("POST", "/api/admin/categories", body, token, origin, 409)

	productBody := func(price int64, active bool) string {
		return fmt.Sprintf(
			`{"category_id":%d,"name":"Coffee","price_minor":%d,"active":%t}`,
			categoryID, price, active,
		)
	}

	call("POST", "/api/admin/products", productBody(-1, true), token, origin, 400)

	call("POST", "/api/admin/products",
		`{"category_id":9223372036854775807,"name":"Orphan","price_minor":100}`,
		token, origin, 400)

	data = call("POST", "/api/admin/products",
		productBody(15000, true), token, origin, 201)

	var p product

	if json.Unmarshal(data, &p) != nil || p.ID <= 0 {
		t.Fatal("invalid product response")
	}

	productPath := fmt.Sprintf("/api/admin/products/%d", p.ID)
	categoryPath := fmt.Sprintf("/api/admin/categories/%d", categoryID)

	checkVisible := func(want bool, price int64) {
		t.Helper()

		data := call("GET", "/api/menu", "", "", "", 200)
		var menu menuResponse

		if json.Unmarshal(data, &menu) != nil {
			t.Fatal("invalid menu response")
		}

		found := false

		for _, item := range menu.Products {
			if item.ID == p.ID {
				found = true
				if item.PriceMinor != price {
					t.Fatal("incorrect product price")
				}
			}
		}

		if found != want {
			t.Fatal("incorrect product visibility")
		}
	}

	checkVisible(true, 15000)

	call("PUT", productPath, productBody(20000, true), token, origin, 200)
	checkVisible(true, 20000)

	call("PUT", productPath, productBody(20000, false), token, origin, 200)
	checkVisible(false, 20000)

	call("PUT", productPath, productBody(20000, true), token, origin, 200)

	call("PUT", categoryPath,
		fmt.Sprintf(`{"name":%q,"active":false}`, name),
		token, origin, 200)

	checkVisible(false, 20000)

	call("GET", "/api/admin/menu", "", token, origin, 200)
}
