package handlers

import (
    "encoding/json"
    "net/http"
)

type contextKey string
const requestIDKey contextKey = "request_id"

func getRequestID(r *http.Request) string {
    if id, ok := r.Context().Value(requestIDKey).(string); ok {
        return id
    }
    return "unknown"
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    if err := json.NewEncoder(w).Encode(data); err != nil {
        http.Error(w, "Internal Server Error", http.StatusInternalServerError)
    }
}