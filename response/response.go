package response

import (
    "encoding/json"
    "net/http"
)

type errorEnvelope struct {
    Error struct {
        Code      string `json:"code"`
        Message   string `json:"message"`
        RequestID string `json:"request_id,omitempty"`
    } `json:"error"`
}

// WriteError отправляет JSON-ответ с ошибкой
func WriteError(w http.ResponseWriter, status int, code, message, requestID string) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    env := errorEnvelope{}
    env.Error.Code = code
    env.Error.Message = message
    env.Error.RequestID = requestID
    json.NewEncoder(w).Encode(env)
}