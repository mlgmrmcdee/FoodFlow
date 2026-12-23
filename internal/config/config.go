package config

import (
	"errors"
	"os"
)

type Config struct{ HTTPAddr, DatabaseURL string }

func Load() (Config, error) {
	c := Config{os.Getenv("HTTP_ADDR"), os.Getenv("DATABASE_URL")}
	if c.HTTPAddr == "" {
		c.HTTPAddr = "127.0.0.1:8080"
	}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	return c, nil
}
