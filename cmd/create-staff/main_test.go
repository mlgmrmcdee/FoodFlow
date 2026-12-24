package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
)

func TestStaffSeedIntegration(t *testing.T) {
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
		t.Fatal(err)
	}

	defer db.Close()

	tx, err := db.Begin(ctx)

	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 3*time.Second,
		)
		defer stop()

		if err := tx.Rollback(cleanup); err != nil {
			t.Errorf("rollback failed: %v", err)
		}
	}()

	token, _, err := auth.NewToken()

	if err != nil {
		t.Fatal(err)
	}

	prefix := strings.ToLower(
		"test-seed-" + token[:16],
	)

	for _, role := range []string{
		"cashier", "cook", "waiter",
	} {
		a := account{
			Login: prefix + "-" + role,
			Role:  role,
		}

		created, err := ensureStaff(
			ctx, tx, a, "test-password-2026!",
		)

		if err != nil || !created {
			t.Fatalf(
				"creation failed for %s: %v",
				role, err,
			)
		}

		var originalHash string
		var savedRole string
		var active bool

		err = tx.QueryRow(ctx, `
            SELECT password_hash,role_code,active
            FROM users WHERE login=$1
        `, a.Login).Scan(
			&originalHash, &savedRole, &active,
		)

		if err != nil ||
			savedRole != role ||
			!active {
			t.Fatalf("incorrect account: %s", role)
		}

		if !strings.HasPrefix(
			originalHash, "$argon2id$",
		) {
			t.Fatal("password is not Argon2id")
		}

		created, err = ensureStaff(
			ctx, tx, a, "different-password-2026!",
		)

		if err != nil || created {
			t.Fatal("account creation is not idempotent")
		}

		var savedHash string

		err = tx.QueryRow(ctx, `
            SELECT password_hash
            FROM users WHERE login=$1
        `, a.Login).Scan(&savedHash)

		if err != nil || savedHash != originalHash {
			t.Fatal("existing password was overwritten")
		}

		wrongRole := a
		wrongRole.Role = "admin"

		if _, err = ensureStaff(
			ctx, tx, wrongRole, "test-password-2026!",
		); err == nil {
			t.Fatal("role conflict accepted")
		}

		if _, err = ensureStaff(
			ctx, tx, a, "short",
		); err == nil {
			t.Fatal("short password accepted")
		}

		_, err = tx.Exec(ctx, `
            UPDATE users SET active=false
            WHERE login=$1
        `, a.Login)

		if err != nil {
			t.Fatal(err)
		}

		if _, err = ensureStaff(
			ctx, tx, a, "test-password-2026!",
		); err == nil {
			t.Fatal("inactive account accepted")
		}

		t.Logf(
			"PASS %s creation, idempotency and safety",
			role,
		)
	}
}
