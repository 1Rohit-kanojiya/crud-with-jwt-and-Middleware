package main

import (
	"context"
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

// run() returns errors instead of exiting, so `defer db.Close()` always runs.
func run() error {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg := LoadConfig()

	db, err := OpenDB(context.Background(), cfg.DSN)
	if err != nil {
		return err
	}
	defer db.Close()
	slog.Info("connected to database")

	api := &API{store: NewStore(db)}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", api.health)
	mux.HandleFunc("POST /todos", api.createTodo)
	mux.HandleFunc("GET /todos", api.listTodos)
	mux.HandleFunc("GET /todos/{id}", api.getTodo)
	mux.HandleFunc("PUT /todos/{id}", api.updateTodo)
	mux.HandleFunc("DELETE /todos/{id}", api.deleteTodo)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           Chain(mux, RequestID, Logging, Recover),
		ReadHeaderTimeout: 5 * time.Second,
	}

	slog.Info("server starting", "addr", cfg.Addr)
	return srv.ListenAndServe()
}
