package main

import "os"

type Config struct {
	Addr string // address the HTTP server listens on
	DSN  string // MySQL connection string
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// LoadConfig reads settings from environment variables.
// The defaults match docker-compose.yml, so local development works with zero setup.
// In production you MUST set DB_DSN yourself.
func LoadConfig() Config {
	return Config{
		Addr: getenv("ADDR", ":8080"),
		DSN: getenv("DB_DSN",
			"todo:todopass@tcp(127.0.0.1:3306)/todos?parseTime=true&charset=utf8mb4"),
	}
}
