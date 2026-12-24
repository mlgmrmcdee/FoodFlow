package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
)

type category struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	SortOrder int    `json:"sort_order"`
}

type product struct {
	ID          int64  `json:"id"`
	CategoryID  int64  `json:"category_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceMinor  int64  `json:"price_minor"`
	Active      bool   `json:"active"`
}

type menuResponse struct {
	Categories []category `json:"categories"`
	Products   []product  `json:"products"`
}

func (a *authAPI) registerMenu(m *http.ServeMux) {
	m.HandleFunc("GET /api/menu", a.publicMenu)
	m.HandleFunc("GET /api/admin/menu", a.adminMenu)
	m.HandleFunc("POST /api/admin/categories", a.saveCategory)
	m.HandleFunc("PUT /api/admin/categories/{id}", a.saveCategory)
	m.HandleFunc("POST /api/admin/products", a.saveProduct)
	m.HandleFunc("PUT /api/admin/products/{id}", a.saveProduct)
}

func menuError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (a *authAPI) menuAllowed(w http.ResponseWriter, r *http.Request) bool {
	u, err := a.current(r)
	if err != nil {
		authError(w, err)
		return false
	}

	if !auth.Allowed(u.Role, "menu.manage") {
		menuError(w, 403, "forbidden")
		return false
	}

	if r.Method != http.MethodGet && !validOrigin(r) {
		menuError(w, 403, "invalid origin")
		return false
	}

	return true
}

func decodeMenu(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()

	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		menuError(w, 400, "invalid JSON")
		return false
	}

	return true
}

func validName(s string) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	return n >= 1 && n <= 120 && !strings.ContainsRune(s, 0)
}

func validCategory(c category) bool {
	return validName(c.Name) &&
		c.SortOrder >= 0 &&
		c.SortOrder <= 100000
}

func validProduct(p product) bool {
	return p.CategoryID > 0 &&
		validName(p.Name) &&
		utf8.RuneCountInString(p.Description) <= 2000 &&
		!strings.ContainsRune(p.Description, 0) &&
		p.PriceMinor >= 0 &&
		p.PriceMinor <= 100000000
}

func menuDBError(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		menuError(w, 404, "not found")
		return
	}

	var pe *pgconn.PgError

	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505":
			menuError(w, 409, "duplicate name")
			return
		case "23503", "23514", "23502":
			menuError(w, 400, "invalid data")
			return
		}
	}

	menuError(w, 503, "database unavailable")
}

func (a *authAPI) publicMenu(w http.ResponseWriter, r *http.Request) {
	a.readMenu(w, r, false)
}

func (a *authAPI) adminMenu(w http.ResponseWriter, r *http.Request) {
	if a.menuAllowed(w, r) {
		a.readMenu(w, r, true)
	}
}

func (a *authAPI) readMenu(w http.ResponseWriter, r *http.Request, all bool) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	result := menuResponse{
		Categories: []category{},
		Products:   []product{},
	}

	tx, err := a.db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		menuDBError(w, err)
		return
	}
	defer tx.Rollback(context.Background())

	rows, err := tx.Query(ctx, `
        SELECT id,name,active,sort_order
        FROM categories
        WHERE ($1 OR active)
        ORDER BY sort_order,id
    `, all)

	if err != nil {
		menuDBError(w, err)
		return
	}

	for rows.Next() {
		var c category
		if err = rows.Scan(&c.ID, &c.Name, &c.Active, &c.SortOrder); err != nil {
			rows.Close()
			menuDBError(w, err)
			return
		}
		result.Categories = append(result.Categories, c)
	}

	rows.Close()

	if rows.Err() != nil {
		menuDBError(w, rows.Err())
		return
	}

	rows, err = tx.Query(ctx, `
        SELECT p.id,p.category_id,p.name,
               p.description,p.price_minor,p.active
        FROM products p
        JOIN categories c ON c.id=p.category_id
        WHERE ($1 OR (p.active AND c.active))
        ORDER BY c.sort_order,p.id
    `, all)

	if err != nil {
		menuDBError(w, err)
		return
	}

	for rows.Next() {
		var p product

		if err = rows.Scan(
			&p.ID, &p.CategoryID, &p.Name,
			&p.Description, &p.PriceMinor, &p.Active,
		); err != nil {
			rows.Close()
			menuDBError(w, err)
			return
		}

		result.Products = append(result.Products, p)
	}

	rows.Close()

	if rows.Err() != nil {
		menuDBError(w, rows.Err())
		return
	}

	if err = tx.Commit(ctx); err != nil {
		menuDBError(w, err)
		return
	}

	writeJSON(w, 200, result)
}

func (a *authAPI) saveCategory(w http.ResponseWriter, r *http.Request) {
	if !a.menuAllowed(w, r) {
		return
	}

	var c category
	c.Active = true

	if !decodeMenu(w, r, &c) {
		return
	}

	c.Name = strings.TrimSpace(c.Name)

	if !validCategory(c) {
		menuError(w, 400, "invalid category")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var err error
	status := 201

	if r.Method == http.MethodPost {
		err = a.db.QueryRow(ctx, `
            INSERT INTO categories(name,active,sort_order)
            VALUES($1,$2,$3)
            RETURNING id
        `, c.Name, c.Active, c.SortOrder).Scan(&c.ID)
	} else {
		id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if e != nil || id <= 0 {
			menuError(w, 400, "invalid id")
			return
		}

		status = 200

		err = a.db.QueryRow(ctx, `
            UPDATE categories
            SET name=$1,active=$2,sort_order=$3
            WHERE id=$4
            RETURNING id
        `, c.Name, c.Active, c.SortOrder, id).Scan(&c.ID)
	}

	if err != nil {
		menuDBError(w, err)
		return
	}

	writeJSON(w, status, c)
}

func (a *authAPI) saveProduct(w http.ResponseWriter, r *http.Request) {
	if !a.menuAllowed(w, r) {
		return
	}

	var p product
	p.Active = true
	p.PriceMinor = -1

	if !decodeMenu(w, r, &p) {
		return
	}

	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)

	if !validProduct(p) {
		menuError(w, 400, "invalid product")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var err error
	status := 201

	if r.Method == http.MethodPost {
		err = a.db.QueryRow(ctx, `
            INSERT INTO products(
                category_id,name,description,price_minor,active
            )
            VALUES($1,$2,$3,$4,$5)
            RETURNING id
        `, p.CategoryID, p.Name, p.Description,
			p.PriceMinor, p.Active).Scan(&p.ID)
	} else {
		id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if e != nil || id <= 0 {
			menuError(w, 400, "invalid id")
			return
		}

		status = 200

		err = a.db.QueryRow(ctx, `
            UPDATE products
            SET category_id=$1,name=$2,description=$3,
                price_minor=$4,active=$5
            WHERE id=$6
            RETURNING id
        `, p.CategoryID, p.Name, p.Description,
			p.PriceMinor, p.Active, id).Scan(&p.ID)
	}

	if err != nil {
		menuDBError(w, err)
		return
	}

	writeJSON(w, status, p)
}
