package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mlgmrmcdee/FoodFlow/internal/order"
)

type staffOrder struct {
	ID            int64     `json:"id"`
	TableID       *int64    `json:"table_id"`
	Status        string    `json:"status"`
	PaymentStatus string    `json:"payment_status"`
	TotalMinor    int64     `json:"total_minor"`
	Version       int       `json:"version"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type staffOrderItem struct {
	ProductID      int64  `json:"product_id"`
	ProductName    string `json:"product_name"`
	UnitPriceMinor int64  `json:"unit_price_minor"`
	Quantity       int    `json:"quantity"`
	LineTotalMinor int64  `json:"line_total_minor"`
}

type staffOrderHistory struct {
	OldStatus *string   `json:"old_status"`
	NewStatus string    `json:"new_status"`
	ActorID   *int64    `json:"actor_id"`
	CreatedAt time.Time `json:"created_at"`
}

type staffOrderDetails struct {
	Order   staffOrder          `json:"order"`
	Items   []staffOrderItem    `json:"items"`
	History []staffOrderHistory `json:"history"`
}

type statusInput struct {
	Status  string `json:"status"`
	Version int    `json:"version"`
}

func (a *authAPI) registerStaffOrders(m *http.ServeMux) {
	m.HandleFunc(
		"GET /api/staff/orders",
		a.listStaffOrders,
	)

	m.HandleFunc(
		"GET /api/staff/orders/{id}",
		a.getStaffOrder,
	)

	m.HandleFunc(
		"PATCH /api/staff/orders/{id}/status",
		a.changeOrderStatus,
	)
}

func (a *authAPI) staffIdentity(
	w http.ResponseWriter,
	r *http.Request,
) (identity, bool) {
	u, err := a.current(r)

	if err != nil {
		authError(w, err)
		return identity{}, false
	}

	if !order.Staff(u.Role) {
		menuError(w, 403, "forbidden")
		return identity{}, false
	}

	return u, true
}

func staffOrderID(
	w http.ResponseWriter,
	r *http.Request,
) (int64, bool) {
	id, err := strconv.ParseInt(
		r.PathValue("id"), 10, 64,
	)

	if err != nil || id <= 0 {
		menuError(w, 400, "invalid order id")
		return 0, false
	}

	return id, true
}

func (a *authAPI) listStaffOrders(
	w http.ResponseWriter,
	r *http.Request,
) {
	if _, ok := a.staffIdentity(w, r); !ok {
		return
	}

	status := r.URL.Query().Get("status")

	if status != "" && !order.ValidStatus(status) {
		menuError(w, 400, "invalid status filter")
		return
	}

	limit := 50

	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)

		if err != nil || value < 1 || value > 100 {
			menuError(w, 400, "invalid limit")
			return
		}

		limit = value
	}

	var before int64

	if raw := r.URL.Query().Get("before"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)

		if err != nil || value <= 0 {
			menuError(w, 400, "invalid cursor")
			return
		}

		before = value
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 5*time.Second,
	)
	defer cancel()

	rows, err := a.db.Query(ctx, `
        SELECT id,table_id,status,payment_status,
               total_minor,version,created_at,updated_at
        FROM orders
        WHERE ($1::text='' OR status=$1)
          AND ($2::bigint=0 OR id<$2)
        ORDER BY id DESC
        LIMIT $3
    `, status, before, limit+1)

	if err != nil {
		menuDBError(w, err)
		return
	}

	defer rows.Close()

	result := make([]staffOrder, 0, limit+1)

	for rows.Next() {
		var item staffOrder

		err = rows.Scan(
			&item.ID,
			&item.TableID,
			&item.Status,
			&item.PaymentStatus,
			&item.TotalMinor,
			&item.Version,
			&item.CreatedAt,
			&item.UpdatedAt,
		)

		if err != nil {
			menuDBError(w, err)
			return
		}

		result = append(result, item)
	}

	if err = rows.Err(); err != nil {
		menuDBError(w, err)
		return
	}

	var nextBefore *int64

	if len(result) > limit {
		result = result[:limit]
		cursor := result[len(result)-1].ID
		nextBefore = &cursor
	}

	writeJSON(w, 200, map[string]any{
		"orders":      result,
		"next_before": nextBefore,
	})
}

func (a *authAPI) getStaffOrder(
	w http.ResponseWriter,
	r *http.Request,
) {
	if _, ok := a.staffIdentity(w, r); !ok {
		return
	}

	id, ok := staffOrderID(w, r)

	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 5*time.Second,
	)
	defer cancel()

	tx, err := a.db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})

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

	result := staffOrderDetails{
		Items:   make([]staffOrderItem, 0),
		History: make([]staffOrderHistory, 0),
	}

	err = tx.QueryRow(ctx, `
        SELECT id,table_id,status,payment_status,
               total_minor,version,created_at,updated_at
        FROM orders
        WHERE id=$1
    `, id).Scan(
		&result.Order.ID,
		&result.Order.TableID,
		&result.Order.Status,
		&result.Order.PaymentStatus,
		&result.Order.TotalMinor,
		&result.Order.Version,
		&result.Order.CreatedAt,
		&result.Order.UpdatedAt,
	)

	if err != nil {
		menuDBError(w, err)
		return
	}

	rows, err := tx.Query(ctx, `
        SELECT product_id,product_name,
               unit_price_minor,quantity,line_total_minor
        FROM order_items
        WHERE order_id=$1
        ORDER BY id
        LIMIT 201
    `, id)

	if err != nil {
		menuDBError(w, err)
		return
	}

	for rows.Next() {
		var item staffOrderItem

		err = rows.Scan(
			&item.ProductID,
			&item.ProductName,
			&item.UnitPriceMinor,
			&item.Quantity,
			&item.LineTotalMinor,
		)

		if err != nil {
			rows.Close()
			menuDBError(w, err)
			return
		}

		result.Items = append(result.Items, item)
	}

	err = rows.Err()
	rows.Close()

	if err != nil {
		menuDBError(w, err)
		return
	}

	rows, err = tx.Query(ctx, `
        SELECT old_status,new_status,actor_id,created_at
        FROM order_status_history
        WHERE order_id=$1
        ORDER BY id
        LIMIT 100
    `, id)

	if err != nil {
		menuDBError(w, err)
		return
	}

	for rows.Next() {
		var item staffOrderHistory

		err = rows.Scan(
			&item.OldStatus,
			&item.NewStatus,
			&item.ActorID,
			&item.CreatedAt,
		)

		if err != nil {
			rows.Close()
			menuDBError(w, err)
			return
		}

		result.History = append(result.History, item)
	}

	err = rows.Err()
	rows.Close()

	if err != nil {
		menuDBError(w, err)
		return
	}

	if err = tx.Commit(ctx); err != nil {
		menuDBError(w, err)
		return
	}

	writeJSON(w, 200, result)
}

func (a *authAPI) changeOrderStatus(
	w http.ResponseWriter,
	r *http.Request,
) {
	u, ok := a.staffIdentity(w, r)

	if !ok {
		return
	}

	if !validOrigin(r) {
		menuError(w, 403, "invalid origin")
		return
	}

	id, ok := staffOrderID(w, r)

	if !ok {
		return
	}

	var input statusInput

	if !decodeMenu(w, r, &input) {
		return
	}

	if !order.ValidStatus(input.Status) ||
		input.Version < 1 {
		menuError(w, 400, "invalid status or version")
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 5*time.Second,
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

	var current orderResult

	err = tx.QueryRow(ctx, `
        SELECT id,status,payment_status,
               total_minor,version
        FROM orders
        WHERE id=$1
    `, id).Scan(
		&current.ID,
		&current.Status,
		&current.PaymentStatus,
		&current.TotalMinor,
		&current.Version,
	)

	if err != nil {
		menuDBError(w, err)
		return
	}

	if current.Version != input.Version {
		menuError(w, 409, "version conflict")
		return
	}

	if !order.CanTransition(
		current.Status, input.Status,
	) {
		menuError(w, 409, "invalid transition")
		return
	}

	if !order.Allowed(
		u.Role, current.Status, input.Status,
	) {
		menuError(w, 403, "forbidden transition")
		return
	}

	if input.Status == "cancelled" &&
		current.PaymentStatus == "paid" {
		menuError(w, 409, "refund required")
		return
	}

	var updated orderResult

	err = tx.QueryRow(ctx, `
        UPDATE orders
        SET status=$1,
            version=version+1,
            updated_at=now()
        WHERE id=$2
          AND version=$3
          AND status=$4
          AND payment_status=$5
        RETURNING id,status,payment_status,
                  total_minor,version
    `,
		input.Status,
		id,
		input.Version,
		current.Status,
		current.PaymentStatus,
	).Scan(
		&updated.ID,
		&updated.Status,
		&updated.PaymentStatus,
		&updated.TotalMinor,
		&updated.Version,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		menuError(w, 409, "version conflict")
		return
	}

	if err != nil {
		menuDBError(w, err)
		return
	}

	_, err = tx.Exec(ctx, `
        INSERT INTO order_status_history(
            order_id,old_status,new_status,actor_id
        )
        VALUES($1,$2,$3,$4)
    `, id, current.Status, input.Status, u.ID)

	if err != nil {
		menuDBError(w, err)
		return
	}

	_, err = tx.Exec(ctx, `
        INSERT INTO audit_log(
            actor_id,action,object_type,object_id
        )
        VALUES($1,$2,'order',$3)
    `,
		u.ID,
		"order.status."+current.Status+"."+input.Status,
		strconv.FormatInt(id, 10),
	)

	if err != nil {
		menuDBError(w, err)
		return
	}

	if err = tx.Commit(ctx); err != nil {
		menuDBError(w, err)
		return
	}

	writeJSON(w, 200, updated)
}
