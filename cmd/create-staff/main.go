package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
)

type account struct {
	Login       string
	Role        string
	PasswordEnv string
}

var accounts = []account{
	{
		Login:       "cashier",
		Role:        "cashier",
		PasswordEnv: "FOODFLOW_CASHIER_PASSWORD",
	},
	{
		Login:       "cook",
		Role:        "cook",
		PasswordEnv: "FOODFLOW_COOK_PASSWORD",
	},
	{
		Login:       "waiter",
		Role:        "waiter",
		PasswordEnv: "FOODFLOW_WAITER_PASSWORD",
	},
}

func ensureStaff(
	ctx context.Context,
	tx pgx.Tx,
	a account,
	password string,
) (bool, error) {
	hash, err := auth.HashPassword(password)

	if err != nil {
		return false, fmt.Errorf(
			"invalid password for %s", a.Login,
		)
	}

	result, err := tx.Exec(ctx, `
        INSERT INTO users(
            login,password_hash,role_code
        )
        VALUES($1,$2,$3)
        ON CONFLICT(login) DO NOTHING
    `, a.Login, hash, a.Role)

	if err != nil {
		return false, err
	}

	var role string
	var active bool

	err = tx.QueryRow(ctx, `
        SELECT role_code,active
        FROM users
        WHERE login=$1
    `, a.Login).Scan(&role, &active)

	if err != nil {
		return false, err
	}

	if role != a.Role || !active {
		return false, fmt.Errorf(
			"existing account %s has incorrect role or is inactive",
			a.Login,
		)
	}

	return result.RowsAffected() == 1, nil
}

func run() error {
	url := os.Getenv("DATABASE_URL")

	if url == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	if os.Getenv("FOODFLOW_DEV_SEED") != "1" {
		return fmt.Errorf(
			"development account creation is disabled",
		)
	}

	passwords := make(map[string]string)

	for _, a := range accounts {
		password := os.Getenv(a.PasswordEnv)

		if len(password) < 12 || len(password) > 256 {
			return fmt.Errorf(
				"invalid or missing %s",
				a.PasswordEnv,
			)
		}

		passwords[a.Login] = password
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	db, err := pgxpool.New(ctx, url)

	if err != nil {
		return fmt.Errorf("database connection failed")
	}

	defer db.Close()

	tx, err := db.Begin(ctx)

	if err != nil {
		return err
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 2*time.Second,
		)
		defer stop()
		_ = tx.Rollback(cleanup)
	}()

	messages := make([]string, 0, len(accounts))

	for _, a := range accounts {
		created, err := ensureStaff(
			ctx, tx, a, passwords[a.Login],
		)

		if err != nil {
			return err
		}

		if created {
			messages = append(
				messages,
				fmt.Sprintf(
					"[CREATED] %s (%s)",
					a.Login, a.Role,
				),
			)
		} else {
			messages = append(
				messages,
				fmt.Sprintf(
					"[EXISTS] %s (%s)",
					a.Login, a.Role,
				),
			)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return err
	}

	for _, message := range messages {
		fmt.Println(message)
	}

	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
