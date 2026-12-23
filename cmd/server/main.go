package main

import (
	"context"
	"errors"
	"github.com/mlgmrmcdee/FoodFlow/internal/config"
	"github.com/mlgmrmcdee/FoodFlow/internal/database"
	"github.com/mlgmrmcdee/FoodFlow/internal/httpapi"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Application stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	db, err := database.Connect(dbCtx, c.DatabaseURL)
	cancel()
	if err != nil {
		return errors.New("database connection failed")
	}
	defer db.Close()
	s := &http.Server{Addr: c.HTTPAddr, Handler: httpapi.WithAuth(httpapi.NewRouter(db), db), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	ch := make(chan error, 1)
	go func() { slog.Info("FoodFlow started", "address", c.HTTPAddr); ch <- s.ListenAndServe() }()
	select {
	case err := <-ch:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.Shutdown(shutdown); err != nil {
			_ = s.Close()
			return err
		}
	}
	return nil
}
