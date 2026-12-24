package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
)

func TestStaffOrderIntegration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")

	if url == "" {
		t.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	db, err := pgxpool.New(ctx, url)

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	token, guestHash, err := auth.NewToken()

	if err != nil {
		t.Fatal(err)
	}

	prefix := strings.ToLower(
		"test-fsm-" + strings.ReplaceAll(token[:16], "_", "x"),
	)

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 8*time.Second,
		)
		defer stop()

		queries := []struct {
			sql string
			arg any
		}{
			{
				`DELETE FROM audit_log
                 WHERE actor_id IN (
                    SELECT id FROM users
                    WHERE login LIKE $1
                 )`,
				prefix + "%",
			},
			{
				`DELETE FROM order_status_history
                 WHERE order_id IN (
                    SELECT id FROM orders
                    WHERE guest_token_hash=$1
                 )`,
				guestHash[:],
			},
			{
				`DELETE FROM order_items
                 WHERE order_id IN (
                    SELECT id FROM orders
                    WHERE guest_token_hash=$1
                 )`,
				guestHash[:],
			},
			{
				`DELETE FROM orders
                 WHERE guest_token_hash=$1`,
				guestHash[:],
			},
			{
				`DELETE FROM sessions
                 WHERE user_id IN (
                    SELECT id FROM users
                    WHERE login LIKE $1
                 )`,
				prefix + "%",
			},
			{
				`DELETE FROM users WHERE login LIKE $1`,
				prefix + "%",
			},
		}

		for _, q := range queries {
			if _, e := db.Exec(
				cleanup, q.sql, q.arg,
			); e != nil {
				t.Errorf("cleanup failed: %v", e)
			}
		}
	}()

	password, err := auth.HashPassword(
		"test-fsm-password-2026",
	)

	if err != nil {
		t.Fatal(err)
	}

	cookies := make(map[string]*http.Cookie)

	for _, role := range []string{
		"admin", "cashier", "cook", "waiter",
	} {
		var userID int64

		err = db.QueryRow(ctx, `
            INSERT INTO users(
                login,password_hash,role_code
            )
            VALUES($1,$2,$3)
            RETURNING id
        `, prefix+"-"+role, password, role).Scan(
			&userID,
		)

		if err != nil {
			t.Fatal(err)
		}

		raw, hash, e := auth.NewToken()

		if e != nil {
			t.Fatal(e)
		}

		_, e = db.Exec(ctx, `
            INSERT INTO sessions(
                token_hash,user_id,expires_at
            )
            VALUES($1,$2,now()+interval '1 hour')
        `, hash[:], userID)

		if e != nil {
			t.Fatal(e)
		}

		cookies[role] = &http.Cookie{
			Name:  "foodflow_session",
			Value: raw,
		}
	}

	newOrder := func() int64 {
		t.Helper()

		var id int64

		e := db.QueryRow(ctx, `
            INSERT INTO orders(
                guest_token_hash,
                idempotency_key,
                request_hash,
                total_minor
            )
            VALUES(
                $1,gen_random_uuid(),$1,30000
            )
            RETURNING id
        `, guestHash[:]).Scan(&id)

		if e != nil {
			t.Fatal(e)
		}

		_, e = db.Exec(ctx, `
            INSERT INTO order_status_history(
                order_id,old_status,new_status
            )
            VALUES($1,NULL,'new')
        `, id)

		if e != nil {
			t.Fatal(e)
		}

		return id
	}

	h := WithAuth(NewRouter(db), db)

	request := func(
		role, method, path, body, origin string,
	) *httptest.ResponseRecorder {
		r := httptest.NewRequest(
			method, path, strings.NewReader(body),
		)

		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)

		if cookie := cookies[role]; cookie != nil {
			r.AddCookie(cookie)
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w
	}

	origin := "http://localhost:5173"

	call := func(
		role, method, path, body, from string,
		want int,
	) *httptest.ResponseRecorder {
		t.Helper()

		w := request(role, method, path, body, from)

		if w.Code != want {
			t.Fatalf(
				"%s %s %s: expected %d got %d: %s",
				role, method, path, want,
				w.Code, w.Body.String(),
			)
		}

		t.Logf(
			"PASS %s %s %s -> %d",
			role, method, path, w.Code,
		)

		return w
	}

	id := newOrder()

	path := "/api/staff/orders/" +
		strconv.FormatInt(id, 10)

	statusPath := path + "/status"

	body := func(status string, version int) string {
		return fmt.Sprintf(
			`{"status":%q,"version":%d}`,
			status, version,
		)
	}

	change := func(
		role, status string,
		version, want int,
	) {
		t.Helper()

		call(
			role, "PATCH", statusPath,
			body(status, version), origin, want,
		)
	}

	call(
		"", "GET", "/api/staff/orders",
		"", origin, 401,
	)

	call(
		"", "GET", path, "", origin, 401,
	)

	call(
		"", "PATCH", statusPath,
		body("accepted", 1), origin, 401,
	)

	call(
		"admin", "GET",
		"/api/staff/orders?limit=101",
		"", origin, 400,
	)

	call(
		"admin", "GET",
		"/api/staff/orders?status=unknown",
		"", origin, 400,
	)

	call(
		"admin", "GET",
		"/api/staff/orders?before=0",
		"", origin, 400,
	)

	call(
		"cashier", "GET",
		"/api/staff/orders?status=new&limit=10",
		"", origin, 200,
	)

	call(
		"admin", "GET",
		"/api/staff/orders/9223372036854775807",
		"", origin, 404,
	)

	call(
		"cook", "GET", path, "", origin, 200,
	)

	call(
		"cashier", "PATCH", statusPath,
		body("accepted", 1),
		"https://invalid.example", 403,
	)

	change("admin", "unknown", 1, 400)
	change("admin", "accepted", 0, 400)
	change("cook", "accepted", 1, 403)
	change("admin", "completed", 1, 409)
	change("cashier", "accepted", 1, 200)
	change("cashier", "cancelled", 1, 409)
	change("cashier", "preparing", 2, 403)
	change("cook", "preparing", 2, 200)
	change("admin", "cancelled", 3, 409)
	change("cook", "ready", 3, 200)
	change("cook", "completed", 4, 403)
	change("waiter", "completed", 4, 200)
	change("admin", "new", 5, 409)

	w := call(
		"admin", "GET", path, "", origin, 200,
	)

	var details staffOrderDetails

	if e := json.Unmarshal(
		w.Body.Bytes(), &details,
	); e != nil {
		t.Fatal(e)
	}

	if details.Order.Status != "completed" ||
		details.Order.Version != 5 ||
		len(details.History) != 5 {
		t.Fatalf("incorrect final order: %+v", details)
	}

	var count int

	err = db.QueryRow(ctx, `
        SELECT count(*) FROM audit_log
        WHERE object_type='order'
          AND object_id=$1
    `, strconv.FormatInt(id, 10)).Scan(&count)

	if err != nil || count != 4 {
		t.Fatalf("incorrect audit count: %d", count)
	}

	t.Log("PASS status history and audit")

	// Test cancellation and terminal state.
	cancelledID := newOrder()

	cancelledPath := "/api/staff/orders/" +
		strconv.FormatInt(cancelledID, 10) + "/status"

	call(
		"cashier", "PATCH", cancelledPath,
		body("cancelled", 1), origin, 200,
	)

	call(
		"admin", "PATCH", cancelledPath,
		body("accepted", 2), origin, 409,
	)

	// Paid orders cannot be cancelled without refund.
	paidID := newOrder()

	_, err = db.Exec(ctx, `
        UPDATE orders SET payment_status='paid'
        WHERE id=$1
    `, paidID)

	if err != nil {
		t.Fatal(err)
	}

	call(
		"admin", "PATCH",
		"/api/staff/orders/"+
			strconv.FormatInt(paidID, 10)+"/status",
		body("cancelled", 1), origin, 409,
	)

	// Concurrent changes using the same version.
	raceID := newOrder()

	racePath := "/api/staff/orders/" +
		strconv.FormatInt(raceID, 10) + "/status"

	var wg sync.WaitGroup
	var responses [2]*httptest.ResponseRecorder

	targets := []string{"accepted", "cancelled"}

	for i := range responses {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			responses[index] = request(
				"cashier", "PATCH", racePath,
				body(targets[index], 1), origin,
			)
		}(i)
	}

	wg.Wait()

	success, conflict := 0, 0

	for _, response := range responses {
		switch response.Code {
		case 200:
			success++
		case 409:
			conflict++
		default:
			t.Fatalf(
				"unexpected concurrent response: %d %s",
				response.Code, response.Body.String(),
			)
		}
	}

	if success != 1 || conflict != 1 {
		t.Fatal("optimistic locking failed")
	}

	var version int

	err = db.QueryRow(ctx, `
        SELECT version FROM orders WHERE id=$1
    `, raceID).Scan(&version)

	if err != nil || version != 2 {
		t.Fatal("incorrect concurrent order version")
	}

	err = db.QueryRow(ctx, `
        SELECT count(*) FROM order_status_history
        WHERE order_id=$1
    `, raceID).Scan(&count)

	if err != nil || count != 2 {
		t.Fatal("duplicate history record")
	}

	err = db.QueryRow(ctx, `
        SELECT count(*) FROM audit_log
        WHERE object_type='order'
          AND object_id=$1
    `, strconv.FormatInt(raceID, 10)).Scan(&count)

	if err != nil || count != 1 {
		t.Fatal("duplicate audit record")
	}

	t.Log("PASS concurrent optimistic locking")
}
