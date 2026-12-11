package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type API struct {
	store *Store
	cfg   Config
	// A valid hash we compare against when a login email doesn't exist,
	// so "unknown email" takes as long as "wrong password".
	dummyHash string
}

func NewAPI(store *Store, cfg Config) (*API, error) {
	dummy, err := HashPassword("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &API{store: store, cfg: cfg, dummyHash: dummy}, nil
}

type todoInput struct {
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("writeJSON failed", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// decodeJSON reads the request body safely: max 1 MiB, no unknown fields, one object only.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("body must contain a single JSON object")
	}
	return nil
}

func getID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

func serverError(w http.ResponseWriter, r *http.Request, what string, err error) {
	slog.Error(what, "request_id", RequestIDFrom(r.Context()), "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func handleStoreError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "todo not found")
		return
	}
	serverError(w, r, "store error", err)
}

// ---------- handlers ----------

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.store.Ping(ctx); err != nil {
		slog.Error("health check failed", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) createTodo(w http.ResponseWriter, r *http.Request) {
	var in todoInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 255 {
		writeError(w, http.StatusUnprocessableEntity, "title is required (max 255 characters)")
		return
	}

	userID := UserIDFrom(r.Context()) // who is calling? (set by Authenticate)
	todo, err := a.store.Create(r.Context(), userID, in.Title, in.Done)
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	slog.Info("todo created", "request_id", RequestIDFrom(r.Context()), "user_id", userID, "todo_id", todo.ID)
	writeJSON(w, http.StatusCreated, todo)
}

func (a *API) listTodos(w http.ResponseWriter, r *http.Request) {
	todos, err := a.store.List(r.Context(), UserIDFrom(r.Context()))
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, todos)
}

func (a *API) getTodo(w http.ResponseWriter, r *http.Request) {
	id, err := getID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	todo, err := a.store.Get(r.Context(), UserIDFrom(r.Context()), id)
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, todo)
}

func (a *API) updateTodo(w http.ResponseWriter, r *http.Request) {
	id, err := getID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	var in todoInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 255 {
		writeError(w, http.StatusUnprocessableEntity, "title is required (max 255 characters)")
		return
	}
	todo, err := a.store.Update(r.Context(), UserIDFrom(r.Context()), id, in.Title, in.Done)
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, todo)
}

func (a *API) deleteTodo(w http.ResponseWriter, r *http.Request) {
	id, err := getID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	if err := a.store.Delete(r.Context(), UserIDFrom(r.Context()), id); err != nil {
		handleStoreError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
