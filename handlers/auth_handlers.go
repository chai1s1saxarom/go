package handlers

import (
    "encoding/json"
    "net/http"
    "time"

    "notesapi/auth"
    "notesapi/response"
)

// Все вспомогательные функции (contextKey, requestIDKey, getRequestID, writeJSON)
// берутся из note_handlers.go, поэтому здесь их не объявляем повторно.

type loginRequest struct {
    Username string `json:"username"`
    Password string `json:"password"`
}

type loginResponse struct {
    AccessToken  string `json:"access_token"`
    RefreshToken string `json:"refresh_token"`
}

type refreshRequest struct {
    RefreshToken string `json:"refresh_token"`
}

var users = map[string]struct {
    Password string
    ID       int64
    Role     string
}{
    "user1": {Password: "pass1", ID: 1, Role: "user"},
    "admin": {Password: "adminpass", ID: 2, Role: "admin"},
}

func LoginHandler(keyManager *auth.KeyManager, refreshStore *auth.RefreshStore) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        var req loginRequest
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
            response.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request", getRequestID(r))
            return
        }
        user, ok := users[req.Username]
        if !ok || user.Password != req.Password {
            response.WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid username or password", getRequestID(r))
            return
        }

        accessToken, err := keyManager.GenerateAccessToken(user.ID, user.Role, 1*time.Hour)
        if err != nil {
            response.WriteError(w, http.StatusInternalServerError, "TOKEN_ERROR", "failed to generate token", getRequestID(r))
            return
        }

        refreshToken, err := refreshStore.Create(user.ID, 7*24*time.Hour)
        if err != nil {
            response.WriteError(w, http.StatusInternalServerError, "REFRESH_ERROR", "failed to create refresh token", getRequestID(r))
            return
        }

        writeJSON(w, http.StatusOK, loginResponse{
            AccessToken:  accessToken,
            RefreshToken: refreshToken,
        })
    }
}

func RefreshHandler(keyManager *auth.KeyManager, refreshStore *auth.RefreshStore) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        var req refreshRequest
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
            response.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request", getRequestID(r))
            return
        }
        userID, valid := refreshStore.Validate(req.RefreshToken)
        if !valid {
            response.WriteError(w, http.StatusUnauthorized, "INVALID_REFRESH", "refresh token invalid or expired", getRequestID(r))
            return
        }
        var role string
        for _, u := range users {
            if u.ID == userID {
                role = u.Role
                break
            }
        }
        if role == "" {
            response.WriteError(w, http.StatusUnauthorized, "USER_NOT_FOUND", "user not found", getRequestID(r))
            return
        }
        accessToken, err := keyManager.GenerateAccessToken(userID, role, 1*time.Hour)
        if err != nil {
            response.WriteError(w, http.StatusInternalServerError, "TOKEN_ERROR", "failed to generate token", getRequestID(r))
            return
        }
        writeJSON(w, http.StatusOK, map[string]string{"access_token": accessToken})
    }
}