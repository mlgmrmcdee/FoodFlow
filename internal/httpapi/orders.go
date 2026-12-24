package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

var orderKeyPattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`,
)

type orderInputItem struct {
	ProductID          int64  `json:"product_id"`
	Quantity           int    `json:"quantity"`
	ExpectedPriceMinor *int64 `json:"expected_price_minor"`
}

type orderInput struct {
	Items []orderInputItem `json:"items"`
}

type orderResult struct {
	ID            int64  `json:"id"`
	Status        string `json:"status"`
	PaymentStatus string `json:"payment_status"`
	TotalMinor    int64  `json:"total_minor"`
	Version       int    `json:"version"`
}

type pricedItem struct {
	ProductID int64
	Name      string
	Price     int64
	Quantity  int
}

func (a *authAPI) registerOrders(m *http.ServeMux) {
	m.HandleFunc("POST /api/orders", a.createOrder)
}

func validOrderInput(in orderInput) bool {
	if len(in.Items) == 0 || len(in.Items) > 50 {
		return false
	}

	seen := make(map[int64]bool)
	totalQuantity := 0

	for _, item := range in.Items {
		if item.ProductID <= 0 ||
			item.Quantity < 1 ||
			item.Quantity > 100 ||
			seen[item.ProductID] ||
			item.ExpectedPriceMinor == nil {
			return false
		}

		if *item.ExpectedPriceMinor < 0 ||
			*item.ExpectedPriceMinor > 100000000 {
			return false
		}

		seen[item.ProductID] = true
		totalQuantity += item.Quantity
	}

	return totalQuantity <= 200
}

func orderFingerprint(in orderInput) [32]byte {
	items := append([]orderInputItem(nil), in.Items...)

	sort.Slice(items, func(i, j int) bool {
		return items[i].ProductID < items[j].ProductID
	})

	data, _ := json.Marshal(items)

	return sha256.Sum256(data)
}

func guestFingerprint(token string) ([32]byte, bool) {
	var empty [32]byte

	raw, err := base64.RawURLEncoding.DecodeString(token)

	if err != nil ||
		len(raw) != 32 ||
		base64.RawURLEncoding.EncodeToString(raw) != token {
		return empty, false
	}

	return sha256.Sum256(raw), true
}

func (a *authAPI) createOrder(
	w http.ResponseWriter,
	r *http.Request,
) {
	if !validOrigin(r) {
		menuError(w, 403, "invalid origin")
		return
	}

	key := r.Header.Get("Idempotency-Key")

	if !orderKeyPattern.MatchString(key) {
		menuError(w, 400, "invalid idempotency key")
		return
	}

	guestHash, ok := guestFingerprint(
		r.Header.Get("X-Guest-Token"),
	)

	if !ok {
		menuError(w, 400, "invalid guest token")
		return
	}

	var in orderInput

	if !decodeMenu(w, r, &in) {
		return
	}

	if !validOrderInput(in) {
		menuError(w, 400, "invalid order items")
		return
	}

	fingerprint := orderFingerprint(in)

	ctx, cancel := context.WithTimeout(
		r.Context(), 8*time.Second,
	)
	defer cancel()

	tx, err := a.db.Begin(ctx)

	if err != nil {
		menuDBError(w, err)
		return
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 2*time.Second,
		)
		defer stop()
		_ = tx.Rollback(cleanup)
	}()

	// Serialize requests using the same idempotency key.
	_, err = tx.Exec(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended(($1::uuid)::text,0)
        )
    `, key)

	if err != nil {
		menuDBError(w, err)
		return
	}

	var result orderResult
	var savedHash, savedGuest []byte

	err = tx.QueryRow(ctx, `
        SELECT id,status,payment_status,total_minor,
               version,request_hash,guest_token_hash
        FROM orders
        WHERE idempotency_key=$1::uuid
    `, key).Scan(
		&result.ID,
		&result.Status,
		&result.PaymentStatus,
		&result.TotalMinor,
		&result.Version,
		&savedHash,
		&savedGuest,
	)

	if err == nil {
		if !bytes.Equal(savedGuest, guestHash[:]) ||
			!bytes.Equal(savedHash, fingerprint[:]) {
			menuError(w, 409, "idempotency conflict")
			return
		}

		if err = tx.Commit(ctx); err != nil {
			menuDBError(w, err)
			return
		}

		writeJSON(w, 200, result)
		return
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		menuDBError(w, err)
		return
	}

	// Stable lock order reduces deadlock risk.
	sort.Slice(in.Items, func(i, j int) bool {
		return in.Items[i].ProductID <
			in.Items[j].ProductID
	})

	items := make([]pricedItem, 0, len(in.Items))
	var total int64

	for _, input := range in.Items {
		item := pricedItem{
			ProductID: input.ProductID,
			Quantity:  input.Quantity,
		}

		// Lock product and category against concurrent changes.
		err = tx.QueryRow(ctx, `
            SELECT p.name,p.price_minor
            FROM products p
            JOIN categories c ON c.id=p.category_id
            WHERE p.id=$1 AND p.active AND c.active
            FOR SHARE OF p,c
        `, input.ProductID).Scan(
			&item.Name, &item.Price,
		)

		if errors.Is(err, pgx.ErrNoRows) {
			menuError(w, 409, "product unavailable")
			return
		}

		if err != nil {
			menuDBError(w, err)
			return
		}

		if item.Price != *input.ExpectedPriceMinor {
			menuError(w, 409, "price changed")
			return
		}

		total += item.Price * int64(item.Quantity)
		items = append(items, item)
	}

	err = tx.QueryRow(ctx, `
        INSERT INTO orders(
            guest_token_hash,
            idempotency_key,
            request_hash,
            total_minor
        )
        VALUES($1,$2::uuid,$3,$4)
        RETURNING id,status,payment_status,
                  total_minor,version
    `,
		guestHash[:],
		key,
		fingerprint[:],
		total,
	).Scan(
		&result.ID,
		&result.Status,
		&result.PaymentStatus,
		&result.TotalMinor,
		&result.Version,
	)

	if err != nil {
		menuDBError(w, err)
		return
	}

	for _, item := range items {
		_, err = tx.Exec(ctx, `
            INSERT INTO order_items(
                order_id,
                product_id,
                product_name,
                unit_price_minor,
                quantity
            )
            VALUES($1,$2,$3,$4,$5)
        `,
			result.ID,
			item.ProductID,
			item.Name,
			item.Price,
			item.Quantity,
		)

		if err != nil {
			menuDBError(w, err)
			return
		}
	}

	_, err = tx.Exec(ctx, `
        INSERT INTO order_status_history(
            order_id,old_status,new_status
        )
        VALUES($1,NULL,'new')
    `, result.ID)

	if err != nil {
		menuDBError(w, err)
		return
	}

	if err = tx.Commit(ctx); err != nil {
		menuDBError(w, err)
		return
	}

	writeJSON(w, 201, result)
}
