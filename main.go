package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := LoadConfig()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	db, err := OpenDB(context.Background(), cfg.DSN)
	if err != nil {
		return err
	}
	defer db.Close()
	slog.Info("connected to database")

	api, err := NewAPI(NewStore(db), cfg)
	if err != nil {
		return err
	}

	// auth wraps a handler with the JWT check.
	auth := Authenticate(cfg.JWTSecret)
	protect := func(h http.HandlerFunc) http.Handler { return auth(h) }

	mux := http.NewServeMux()

	// PUBLIC routes
	mux.HandleFunc("GET /healthz", api.health)
	mux.HandleFunc("POST /auth/register", api.register)
	mux.HandleFunc("POST /auth/login", api.login)

	// PROTECTED routes (valid token required)
	mux.Handle("POST /todos", protect(api.createTodo))
	mux.Handle("GET /todos", protect(api.listTodos))
	mux.Handle("GET /todos/{id}", protect(api.getTodo))
	mux.Handle("PUT /todos/{id}", protect(api.updateTodo))
	mux.Handle("DELETE /todos/{id}", protect(api.deleteTodo))

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           Chain(mux, RequestID, Logging, Recover),
		ReadHeaderTimeout: 5 * time.Second,
	}

	slog.Info("server starting", "addr", cfg.Addr)
	return srv.ListenAndServe()
}
