package main

import (
	"errors"
	"fmt"
	"os"
	"time"
)

type Config struct {
	Addr      string
	DSN       string
	JWTSecret []byte        // key used to sign and verify tokens
	JWTTTL    time.Duration // how long a token stays valid
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func LoadConfig() (Config, error) {
	cfg := Config{
		Addr: getenv("ADDR", ":8080"),
		DSN: getenv("DB_DSN",
			"todo:todopass@tcp(127.0.0.1:3306)/todos?parseTime=true&charset=utf8mb4"),
	}

	// The secret has NO default on purpose: a default secret is a published secret.
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return cfg, errors.New("JWT_SECRET is required and must be at least 32 characters")
	}
	cfg.JWTSecret = []byte(secret)

	ttl, err := time.ParseDuration(getenv("JWT_TTL", "15m"))
	if err != nil || ttl <= 0 {
		return cfg, fmt.Errorf("invalid JWT_TTL %q (examples: 15m, 1h)", os.Getenv("JWT_TTL"))
	}
	cfg.JWTTTL = ttl
	return cfg, nil
}
