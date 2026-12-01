package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type API struct {
	store *Store
}

// What the client is allowed to send us.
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

func getID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

// handleStoreError turns a store error into the right HTTP response.
func handleStoreError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "todo not found")
		return
	}
	// Anything else is OUR problem: log the details, show the client nothing sensitive.
	slog.Error("store error", "request_id", RequestIDFrom(r.Context()), "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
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

// CREATE: POST /todos
func (a *API) createTodo(w http.ResponseWriter, r *http.Request) {
	var in todoInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 255 {
		writeError(w, http.StatusUnprocessableEntity, "title is required (max 255 characters)")
		return
	}

	todo, err := a.store.Create(r.Context(), in.Title, in.Done)
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	slog.Info("todo created", "request_id", RequestIDFrom(r.Context()), "todo_id", todo.ID)
	writeJSON(w, http.StatusCreated, todo)
}

// READ (all): GET /todos
func (a *API) listTodos(w http.ResponseWriter, r *http.Request) {
	todos, err := a.store.List(r.Context())
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, todos)
}

// READ (one): GET /todos/{id}
func (a *API) getTodo(w http.ResponseWriter, r *http.Request) {
	id, err := getID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	todo, err := a.store.Get(r.Context(), id)
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, todo)
}

// UPDATE: PUT /todos/{id}
func (a *API) updateTodo(w http.ResponseWriter, r *http.Request) {
	id, err := getID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	var in todoInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 255 {
		writeError(w, http.StatusUnprocessableEntity, "title is required (max 255 characters)")
		return
	}

	todo, err := a.store.Update(r.Context(), id, in.Title, in.Done)
	if err != nil {
		handleStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, todo)
}

// DELETE: DELETE /todos/{id}
func (a *API) deleteTodo(w http.ResponseWriter, r *http.Request) {
	id, err := getID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	if err := a.store.Delete(r.Context(), id); err != nil {
		handleStoreError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
