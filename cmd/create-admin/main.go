package main

import (
	"context"
	"fmt"
	"github.com/mlgmrmcdee/FoodFlow/internal/auth"
	"github.com/mlgmrmcdee/FoodFlow/internal/database"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Admin setup failed")
		os.Exit(1)
	}
}
func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, e := database.Connect(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		return e
	}
	defer db.Close()
	var exists bool
	if e = db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE login='admin')").Scan(&exists); e != nil {
		return e
	}
	if exists {
		fmt.Println("Admin already exists; unchanged")
		return nil
	}
	h, e := auth.HashPassword(os.Getenv("FOODFLOW_ADMIN_PASSWORD"))
	if e != nil {
		return e
	}
	_, e = db.Exec(ctx, "INSERT INTO users(login,password_hash,role_code) VALUES('admin',$1,'admin') ON CONFLICT(login) DO NOTHING", h)
	return e
}
