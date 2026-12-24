package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
)

func TestOrderValidation(t *testing.T) {
	price := int64(15000)

	item := orderInputItem{
		ProductID:          1,
		Quantity:           2,
		ExpectedPriceMinor: &price,
	}

	if !validOrderInput(orderInput{
		Items: []orderInputItem{item},
	}) {
		t.Fatal("valid order rejected")
	}

	if validOrderInput(orderInput{}) {
		t.Fatal("empty order accepted")
	}

	if validOrderInput(orderInput{
		Items: []orderInputItem{item, item},
	}) {
		t.Fatal("duplicate product accepted")
	}

	for _, q := range []int{-1, 0, 101} {
		bad := item
		bad.Quantity = q

		if validOrderInput(orderInput{
			Items: []orderInputItem{bad},
		}) {
			t.Fatal("invalid quantity accepted")
		}
	}

	bad := item
	bad.ExpectedPriceMinor = nil

	if validOrderInput(orderInput{
		Items: []orderInputItem{bad},
	}) {
		t.Fatal("missing expected price accepted")
	}
}

func TestOrderIntegration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")

	if url == "" {
		t.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 45*time.Second,
	)
	defer cancel()

	db, err := pgxpool.New(ctx, url)

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	guest, _, err := auth.NewToken()

	if err != nil {
		t.Fatal(err)
	}

	guestHash, ok := guestFingerprint(guest)

	if !ok {
		t.Fatal("invalid test token")
	}

	otherGuest, _, err := auth.NewToken()

	if err != nil {
		t.Fatal(err)
	}

	var categoryID, productID int64

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 5*time.Second,
		)
		defer stop()

		queries := []struct {
			sql string
			arg any
		}{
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
				`DELETE FROM products
                 WHERE category_id=$1`,
				categoryID,
			},
			{
				`DELETE FROM categories WHERE id=$1`,
				categoryID,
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

	err = db.QueryRow(ctx, `
        INSERT INTO categories(name)
        VALUES($1) RETURNING id
    `, "test-order-"+guest[:16]).Scan(&categoryID)

	if err != nil {
		t.Fatal(err)
	}

	err = db.QueryRow(ctx, `
        INSERT INTO products(
            category_id,name,price_minor
        )
        VALUES($1,'Test coffee',15000)
        RETURNING id
    `, categoryID).Scan(&productID)

	if err != nil {
		t.Fatal(err)
	}

	newKey := func() string {
		t.Helper()

		var key string

		if e := db.QueryRow(ctx, `
            SELECT gen_random_uuid()::text
        `).Scan(&key); e != nil {
			t.Fatal(e)
		}

		return key
	}

	body := func(q int, price int64) string {
		return fmt.Sprintf(
			`{"items":[{"product_id":%d,"quantity":%d,"expected_price_minor":%d}]}`,
			productID, q, price,
		)
	}

	h := WithAuth(NewRouter(db), db)

	request := func(
		key, token, data, origin string,
	) *httptest.ResponseRecorder {
		r := httptest.NewRequest(
			"POST", "/api/orders",
			strings.NewReader(data),
		)

		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-Guest-Token", token)

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w
	}

	origin := "http://localhost:5173"

	call := func(
		key, token, data, from string,
		want int,
	) orderResult {
		t.Helper()

		w := request(key, token, data, from)

		if w.Code != want {
			t.Fatalf(
				"expected %d got %d: %s",
				want, w.Code, w.Body.String(),
			)
		}

		t.Logf("PASS POST /api/orders -> %d", w.Code)

		var result orderResult

		if want == 200 || want == 201 {
			if e := json.Unmarshal(
				w.Body.Bytes(), &result,
			); e != nil {
				t.Fatal(e)
			}
		}

		return result
	}

	call(
		"invalid", guest, body(2, 15000),
		origin, 400,
	)

	call(
		newKey(), "invalid", body(2, 15000),
		origin, 400,
	)

	call(
		newKey(), guest, body(2, 15000),
		"https://invalid.example", 403,
	)

	call(
		newKey(), guest, `{"items":[]}`,
		origin, 400,
	)

	call(
		newKey(), guest, body(0, 15000),
		origin, 400,
	)

	call(
		newKey(), guest, body(2, 1),
		origin, 409,
	)

	key := newKey()

	created := call(
		key, guest, body(2, 15000),
		origin, 201,
	)

	if created.ID <= 0 ||
		created.TotalMinor != 30000 ||
		created.Status != "new" ||
		created.PaymentStatus != "unpaid" ||
		created.Version != 1 {
		t.Fatalf("incorrect order: %+v", created)
	}

	repeated := call(
		key, guest, body(2, 15000),
		origin, 200,
	)

	if repeated.ID != created.ID {
		t.Fatal("duplicate order created")
	}

	call(
		key, guest, body(3, 15000),
		origin, 409,
	)

	call(
		key, otherGuest, body(2, 15000),
		origin, 409,
	)

	// Two simultaneous requests must create one order.
	concurrentKey := newKey()

	var wg sync.WaitGroup
	var responses [2]*httptest.ResponseRecorder

	for i := range responses {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			responses[index] = request(
				concurrentKey, guest,
				body(1, 15000), origin,
			)
		}(i)
	}

	wg.Wait()

	first, second := responses[0], responses[1]

	if !((first.Code == 201 && second.Code == 200) ||
		(first.Code == 200 && second.Code == 201)) {
		t.Fatalf(
			"concurrent requests: %d and %d",
			first.Code, second.Code,
		)
	}

	var r1, r2 orderResult

	if json.Unmarshal(first.Body.Bytes(), &r1) != nil ||
		json.Unmarshal(second.Body.Bytes(), &r2) != nil ||
		r1.ID != r2.ID {
		t.Fatal("concurrent duplicate detected")
	}

	t.Log("PASS concurrent idempotency")

	// Change the product price.
	_, err = db.Exec(ctx, `
        UPDATE products SET price_minor=20000
        WHERE id=$1
    `, productID)

	if err != nil {
		t.Fatal(err)
	}

	call(
		newKey(), guest, body(2, 15000),
		origin, 409,
	)

	// Existing orders must retain their original price.
	var savedPrice, savedTotal int64
	var savedName string

	err = db.QueryRow(ctx, `
        SELECT unit_price_minor,line_total_minor,
               product_name
        FROM order_items
        WHERE order_id=$1
    `, created.ID).Scan(
		&savedPrice, &savedTotal, &savedName,
	)

	if err != nil ||
		savedPrice != 15000 ||
		savedTotal != 30000 ||
		savedName != "Test coffee" {
		t.Fatal("order snapshot changed")
	}

	// Replay still succeeds after price change.
	call(
		key, guest, body(2, 15000),
		origin, 200,
	)

	_, err = db.Exec(ctx, `
        UPDATE products SET active=false
        WHERE id=$1
    `, productID)

	if err != nil {
		t.Fatal(err)
	}

	call(
		newKey(), guest, body(2, 20000),
		origin, 409,
	)

	_, err = db.Exec(ctx, `
        UPDATE products SET active=true
        WHERE id=$1
    `, productID)

	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(ctx, `
        UPDATE categories SET active=false
        WHERE id=$1
    `, categoryID)

	if err != nil {
		t.Fatal(err)
	}

	call(
		newKey(), guest, body(2, 20000),
		origin, 409,
	)

	var count int

	err = db.QueryRow(ctx, `
        SELECT count(*) FROM orders
        WHERE guest_token_hash=$1
    `, guestHash[:]).Scan(&count)

	if err != nil || count != 2 {
		t.Fatalf("unexpected order count: %d", count)
	}

	err = db.QueryRow(ctx, `
        SELECT count(*) FROM order_status_history
        WHERE order_id=$1
          AND old_status IS NULL
          AND new_status='new'
    `, created.ID).Scan(&count)

	if err != nil || count != 1 {
		t.Fatal("initial order history missing")
	}

	t.Log("PASS order persistence and history")
}
