package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// POST /auth/register
func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	email := strings.ToLower(strings.TrimSpace(in.Email))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 255 {
		writeError(w, http.StatusUnprocessableEntity, "invalid email")
		return
	}
	if len(in.Password) < 8 || len(in.Password) > 128 {
		writeError(w, http.StatusUnprocessableEntity, "password must be 8 to 128 characters")
		return
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		serverError(w, r, "hash password", err)
		return
	}

	user, err := a.store.CreateUser(r.Context(), email, hash)
	if errors.Is(err, ErrDuplicate) {
		writeError(w, http.StatusConflict, "email already registered")
		return
	}
	if err != nil {
		serverError(w, r, "create user", err)
		return
	}

	slog.Info("user registered", "request_id", RequestIDFrom(r.Context()), "user_id", user.ID)
	writeJSON(w, http.StatusCreated, user)
}

// POST /auth/login
func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))

	user, err := a.store.GetUserByEmail(r.Context(), email)
	if errors.Is(err, ErrNotFound) {
		CheckPassword(in.Password, a.dummyHash) // burn the same time as a real check
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		serverError(w, r, "get user", err)
		return
	}

	if !CheckPassword(in.Password, user.PasswordHash) {
		slog.Warn("login failed", "request_id", RequestIDFrom(r.Context()), "user_id", user.ID)
		writeError(w, http.StatusUnauthorized, "invalid credentials") // same message as above
		return
	}

	token, err := SignToken(a.cfg.JWTSecret, user.ID, a.cfg.JWTTTL, time.Now())
	if err != nil {
		serverError(w, r, "sign token", err)
		return
	}

	slog.Info("login succeeded", "request_id", RequestIDFrom(r.Context()), "user_id", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   int(a.cfg.JWTTTL.Seconds()),
	})
}
