package middleware

import (
    "context"
    "net/http"
    "strings"
    "log"

    "notesapi/auth"
    "notesapi/response"
)

type contextKey string

const (
    UserIDKey contextKey = "user_id"
    RoleKey   contextKey = "role"
)

func Auth(keyManager *auth.KeyManager) func(http.HandlerFunc) http.HandlerFunc {
    return func(next http.HandlerFunc) http.HandlerFunc {
        return func(w http.ResponseWriter, r *http.Request) {
            log.Println("[Auth] middleware started")
            authHeader := r.Header.Get("Authorization")
            if authHeader == "" {
                response.WriteError(w, http.StatusUnauthorized, "MISSING_TOKEN", "authorization header required", "")
                return
            }
            parts := strings.SplitN(authHeader, " ", 2)
            if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
                response.WriteError(w, http.StatusUnauthorized, "INVALID_AUTH_SCHEME", "expected Bearer token", "")
                return
            }
            tokenString := parts[1]
            claims, err := keyManager.VerifyToken(tokenString)
            if err != nil {
                response.WriteError(w, http.StatusUnauthorized, "INVALID_TOKEN", err.Error(), "")
                return
            }
            log.Println("[Auth] token verified, userID:", claims.UserID)
            ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
            ctx = context.WithValue(ctx, RoleKey, claims.Role)
            next.ServeHTTP(w, r.WithContext(ctx))
        }
    }
}

func RequireRole(allowedRole string) func(http.HandlerFunc) http.HandlerFunc {
    return func(next http.HandlerFunc) http.HandlerFunc {
        return func(w http.ResponseWriter, r *http.Request) {
            role, ok := r.Context().Value(RoleKey).(string)
            if !ok || role != allowedRole {
                response.WriteError(w, http.StatusForbidden, "FORBIDDEN", "insufficient permissions", "")
                return
            }
            next.ServeHTTP(w, r)
        }
    }
}