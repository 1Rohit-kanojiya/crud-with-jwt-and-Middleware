package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const userIDKey ctxKey = "user_id" // ctxKey type comes from middleware.go

// UserIDFrom returns the logged-in user's id. Only valid behind Authenticate.
func UserIDFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(userIDKey).(int64)
	return id
}

// Authenticate protects a handler: no valid token, no entry.
func Authenticate(secret []byte) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Expected header:   Authorization: Bearer <token>
			scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
				unauthorized(w, "missing or malformed Authorization header")
				return
			}

			claims, err := VerifyToken(secret, token, time.Now())
			if err != nil {
				slog.Warn("auth failed",
					"request_id", RequestIDFrom(r.Context()), "reason", err.Error())
				if errors.Is(err, ErrExpiredToken) {
					unauthorized(w, "token expired")
				} else {
					unauthorized(w, "invalid token")
				}
				return // <-- we do NOT call next: the request stops here
			}

			// Token is good: remember who this is for the handlers further down.
			ctx := context.WithValue(r.Context(), userIDKey, claims.Subject)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func unauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="todoapi"`)
	writeError(w, http.StatusUnauthorized, message)
}
