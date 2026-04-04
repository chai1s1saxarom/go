package handlers

import (
    "database/sql"
    "encoding/json"
    "errors"
    "net/http"
    "strconv"
    "strings"
    "context"

    "github.com/google/uuid"

    "notesapi/models"
    "notesapi/repository"
    "notesapi/response"
    "notesapi/middleware" // добавлен импорт
)

// Контекстные ключи для request_id (локальный, не экспортируется)
type contextKey string
const requestIDKey contextKey = "request_id"

// Вспомогательные функции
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

// RequestIDMiddleware – добавляет ID запроса
func RequestIDMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        reqID := uuid.New().String()
        ctx := context.WithValue(r.Context(), requestIDKey, reqID)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}

// AuthMiddleware – заглушка (используйте настоящий middleware из пакета middleware)
func AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        // Здесь должна быть реальная аутентификация.
        // Для совместимости с middleware.Auth – просто передаём дальше,
        // т.к. реальная проверка уже выполнена до вызова обработчика.
        // Но если используется как замена, то нужно заполнить контекст.
        // В вашем проекте используйте middleware.Auth, а этот метод можно удалить.
        next.ServeHTTP(w, r)
    }
}

// Валидация
func validateRequired(s string) bool {
    return strings.TrimSpace(s) != ""
}

func validateLength(s string, min, max int) bool {
    l := len(strings.TrimSpace(s))
    return l >= min && l <= max
}

// Обработчики
type NoteHandlers struct {
    repo *repository.NoteRepository
}

func NewNoteHandlers(repo *repository.NoteRepository) *NoteHandlers {
    return &NoteHandlers{repo: repo}
}

// POST /notes
func (h *NoteHandlers) Create(w http.ResponseWriter, r *http.Request) {
    // Используем ключ из middleware
    userID, ok := r.Context().Value(middleware.UserIDKey).(int64)
    if !ok || userID == 0 {
        response.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user not authenticated", getRequestID(r))
        return
    }

    var req models.CreateNoteRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        response.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body", getRequestID(r))
        return
    }
    if !validateRequired(req.Title) {
        response.WriteError(w, http.StatusBadRequest, "MISSING_TITLE", "title is required", getRequestID(r))
        return
    }
    if !validateLength(req.Title, 1, 255) {
        response.WriteError(w, http.StatusBadRequest, "INVALID_TITLE", "title must be 1-255 characters", getRequestID(r))
        return
    }
    if !validateRequired(req.Content) {
        response.WriteError(w, http.StatusBadRequest, "MISSING_CONTENT", "content is required", getRequestID(r))
        return
    }

    note, err := h.repo.Create(r.Context(), req, userID)
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", err.Error(), getRequestID(r))
        return
    }
    writeJSON(w, http.StatusCreated, note)
}

// GET /notes/{id}
func (h *NoteHandlers) GetByID(w http.ResponseWriter, r *http.Request) {
    userID, ok := r.Context().Value(middleware.UserIDKey).(int64)
    if !ok || userID == 0 {
        response.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user not authenticated", getRequestID(r))
        return
    }
    role, _ := r.Context().Value(middleware.RoleKey).(string)

    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        response.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", getRequestID(r))
        return
    }

    ownerID, err := h.repo.GetOwnerID(r.Context(), id)
    if errors.Is(err, sql.ErrNoRows) {
        response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
        return
    }
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to fetch owner", getRequestID(r))
        return
    }

    if role != "admin" && userID != ownerID {
        response.WriteError(w, http.StatusForbidden, "FORBIDDEN", "you are not the owner of this note", getRequestID(r))
        return
    }

    note, err := h.repo.GetByID(r.Context(), id)
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to get note", getRequestID(r))
        return
    }
    writeJSON(w, http.StatusOK, note)
}

// GET /notes
func (h *NoteHandlers) List(w http.ResponseWriter, r *http.Request) {
    userID, ok := r.Context().Value(middleware.UserIDKey).(int64)
    if !ok || userID == 0 {
        response.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user not authenticated", getRequestID(r))
        return
    }
    role, _ := r.Context().Value(middleware.RoleKey).(string)

    limit := 20
    if l := r.URL.Query().Get("limit"); l != "" {
        if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
            limit = parsed
        }
    }
    cursor := r.URL.Query().Get("cursor")

    var notes []models.Note
    var nextCursor string
    var err error

    if role == "admin" {
        notes, nextCursor, err = h.repo.ListAll(r.Context(), limit, cursor)
    } else {
        notes, nextCursor, err = h.repo.ListByUser(r.Context(), userID, limit, cursor)
    }

    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to list notes", getRequestID(r))
        return
    }
    resp := models.ListNotesResponse{Items: notes, NextCursor: nextCursor}
    writeJSON(w, http.StatusOK, resp)
}

// PUT /notes/{id}
func (h *NoteHandlers) Update(w http.ResponseWriter, r *http.Request) {
    userID, ok := r.Context().Value(middleware.UserIDKey).(int64)
    if !ok || userID == 0 {
        response.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user not authenticated", getRequestID(r))
        return
    }
    role, _ := r.Context().Value(middleware.RoleKey).(string)

    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        response.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", getRequestID(r))
        return
    }

    ownerID, err := h.repo.GetOwnerID(r.Context(), id)
    if errors.Is(err, sql.ErrNoRows) {
        response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
        return
    }
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to fetch owner", getRequestID(r))
        return
    }

    if role != "admin" && userID != ownerID {
        response.WriteError(w, http.StatusForbidden, "FORBIDDEN", "you are not the owner of this note", getRequestID(r))
        return
    }

    var req models.CreateNoteRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        response.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body", getRequestID(r))
        return
    }
    if !validateRequired(req.Title) {
        response.WriteError(w, http.StatusBadRequest, "MISSING_TITLE", "title is required", getRequestID(r))
        return
    }
    if !validateLength(req.Title, 1, 255) {
        response.WriteError(w, http.StatusBadRequest, "INVALID_TITLE", "title must be 1-255 characters", getRequestID(r))
        return
    }
    if !validateRequired(req.Content) {
        response.WriteError(w, http.StatusBadRequest, "MISSING_CONTENT", "content is required", getRequestID(r))
        return
    }

    note, err := h.repo.Update(r.Context(), id, req)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
            return
        }
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to update note", getRequestID(r))
        return
    }
    writeJSON(w, http.StatusOK, note)
}

// PATCH /notes/{id}
func (h *NoteHandlers) Patch(w http.ResponseWriter, r *http.Request) {
    userID, ok := r.Context().Value(middleware.UserIDKey).(int64)
    if !ok || userID == 0 {
        response.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user not authenticated", getRequestID(r))
        return
    }
    role, _ := r.Context().Value(middleware.RoleKey).(string)

    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        response.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", getRequestID(r))
        return
    }

    ownerID, err := h.repo.GetOwnerID(r.Context(), id)
    if errors.Is(err, sql.ErrNoRows) {
        response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
        return
    }
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to fetch owner", getRequestID(r))
        return
    }

    if role != "admin" && userID != ownerID {
        response.WriteError(w, http.StatusForbidden, "FORBIDDEN", "you are not the owner of this note", getRequestID(r))
        return
    }

    var req models.UpdateNoteRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        response.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body", getRequestID(r))
        return
    }
    if req.Title != nil && !validateLength(*req.Title, 1, 255) {
        response.WriteError(w, http.StatusBadRequest, "INVALID_TITLE", "title must be 1-255 characters", getRequestID(r))
        return
    }
    if req.Content != nil && !validateRequired(*req.Content) {
        response.WriteError(w, http.StatusBadRequest, "INVALID_CONTENT", "content cannot be empty", getRequestID(r))
        return
    }

    note, err := h.repo.Patch(r.Context(), id, req)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
            return
        }
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to patch note", getRequestID(r))
        return
    }
    writeJSON(w, http.StatusOK, note)
}

// DELETE /notes/{id}
func (h *NoteHandlers) Delete(w http.ResponseWriter, r *http.Request) {
    userID, ok := r.Context().Value(middleware.UserIDKey).(int64)
    if !ok || userID == 0 {
        response.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user not authenticated", getRequestID(r))
        return
    }
    role, _ := r.Context().Value(middleware.RoleKey).(string)

    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        response.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", getRequestID(r))
        return
    }

    ownerID, err := h.repo.GetOwnerID(r.Context(), id)
    if errors.Is(err, sql.ErrNoRows) {
        response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
        return
    }
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to fetch owner", getRequestID(r))
        return
    }

    if role != "admin" && userID != ownerID {
        response.WriteError(w, http.StatusForbidden, "FORBIDDEN", "you are not the owner", getRequestID(r))
        return
    }

    err = h.repo.Delete(r.Context(), id)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
            return
        }
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to delete note", getRequestID(r))
        return
    }
    w.WriteHeader(http.StatusNoContent)
}

// GET /notes/{id}/audit
func (h *NoteHandlers) GetAudit(w http.ResponseWriter, r *http.Request) {
    userID, ok := r.Context().Value(middleware.UserIDKey).(int64)
    if !ok || userID == 0 {
        response.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user not authenticated", getRequestID(r))
        return
    }
    role, _ := r.Context().Value(middleware.RoleKey).(string)

    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        response.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", getRequestID(r))
        return
    }

    ownerID, err := h.repo.GetOwnerID(r.Context(), id)
    if errors.Is(err, sql.ErrNoRows) {
        response.WriteError(w, http.StatusNotFound, "NOT_FOUND", "note not found", getRequestID(r))
        return
    }
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to fetch owner", getRequestID(r))
        return
    }

    if role != "admin" && userID != ownerID {
        response.WriteError(w, http.StatusForbidden, "FORBIDDEN", "you are not the owner", getRequestID(r))
        return
    }

    entries, err := h.repo.GetAuditByNoteID(r.Context(), id)
    if err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DB_ERROR", "failed to fetch audit log", getRequestID(r))
        return
    }
    writeJSON(w, http.StatusOK, entries)
}