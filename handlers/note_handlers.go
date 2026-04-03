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
)

// Контекстный ключ для request_id
type contextKey string

const requestIDKey contextKey = "request_id"

// Error envelope
type errorEnvelope struct {
    Error struct {
        Code      string `json:"code"`
        Message   string `json:"message"`
        RequestID string `json:"request_id"`
    } `json:"error"`
}

func newErrorEnvelope(code, message, requestID string) errorEnvelope {
    return errorEnvelope{
        Error: struct {
            Code      string `json:"code"`
            Message   string `json:"message"`
            RequestID string `json:"request_id"`
        }{Code: code, Message: message, RequestID: requestID},
    }
}

// Вспомогательные функции
func writeJSON(w http.ResponseWriter, status int, data interface{}) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    if err := json.NewEncoder(w).Encode(data); err != nil {
        http.Error(w, "Internal Server Error", http.StatusInternalServerError)
    }
}

func writeError(w http.ResponseWriter, status int, code, message string, r *http.Request) {
    reqID := getRequestID(r)
    env := newErrorEnvelope(code, message, reqID)
    writeJSON(w, status, env)
}

// Middleware для генерации request_id
func RequestIDMiddleware(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        reqID := uuid.New().String()
        ctx := context.WithValue(r.Context(), requestIDKey, reqID)
        next.ServeHTTP(w, r.WithContext(ctx))
    }
}

func getRequestID(r *http.Request) string {
    if id, ok := r.Context().Value(requestIDKey).(string); ok {
        return id
    }
    return "unknown"
}

// Валидационные хелперы (можно вынести в отдельный пакет)
func validateRequired(s string) bool {
    return strings.TrimSpace(s) != ""
}

func validateLength(s string, min, max int) bool {
    l := len(strings.TrimSpace(s))
    return l >= min && l <= max
}

type NoteHandlers struct {
    repo *repository.NoteRepository
}

func NewNoteHandlers(repo *repository.NoteRepository) *NoteHandlers {
    return &NoteHandlers{repo: repo}
}

// POST /notes
func (h *NoteHandlers) Create(w http.ResponseWriter, r *http.Request) {
    var req models.CreateNoteRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body", r)
        return
    }
    if !validateRequired(req.Title) {
        writeError(w, http.StatusBadRequest, "MISSING_TITLE", "title is required", r)
        return
    }
    if !validateLength(req.Title, 1, 255) {
        writeError(w, http.StatusBadRequest, "INVALID_TITLE", "title must be 1-255 characters", r)
        return
    }
    if !validateRequired(req.Content) {
        writeError(w, http.StatusBadRequest, "MISSING_CONTENT", "content is required", r)
        return
    }

    note, err := h.repo.Create(r.Context(), req)
    if err != nil {
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to create note", r)
        return
    }
    writeJSON(w, http.StatusCreated, note)
}

// GET /notes/{id}
func (h *NoteHandlers) GetByID(w http.ResponseWriter, r *http.Request) {
    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        writeError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", r)
        return
    }

    note, err := h.repo.GetByID(r.Context(), id)
    if errors.Is(err, sql.ErrNoRows) {
        writeError(w, http.StatusNotFound, "NOT_FOUND", "note not found", r)
        return
    }
    if err != nil {
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to get note", r)
        return
    }
    writeJSON(w, http.StatusOK, note)
}

// GET /notes?limit=15&cursor=...
func (h *NoteHandlers) List(w http.ResponseWriter, r *http.Request) {
    limit := 20
    if l := r.URL.Query().Get("limit"); l != "" {
        if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
            limit = parsed
        }
    }
    cursor := r.URL.Query().Get("cursor")

    notes, nextCursor, err := h.repo.ListCursor(r.Context(), limit, cursor)
    if err != nil {
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to list notes", r)
        return
    }
    resp := models.ListNotesResponse{
        Items:      notes,
        NextCursor: nextCursor,
    }
    writeJSON(w, http.StatusOK, resp)
}

// PUT /notes/{id} – полное обновление
func (h *NoteHandlers) Update(w http.ResponseWriter, r *http.Request) {
    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        writeError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", r)
        return
    }

    var req models.CreateNoteRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body", r)
        return
    }
    if !validateRequired(req.Title) {
        writeError(w, http.StatusBadRequest, "MISSING_TITLE", "title is required", r)
        return
    }
    if !validateLength(req.Title, 1, 255) {
        writeError(w, http.StatusBadRequest, "INVALID_TITLE", "title must be 1-255 characters", r)
        return
    }
    if !validateRequired(req.Content) {
        writeError(w, http.StatusBadRequest, "MISSING_CONTENT", "content is required", r)
        return
    }

    note, err := h.repo.Update(r.Context(), id, req)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            writeError(w, http.StatusNotFound, "NOT_FOUND", "note not found", r)
            return
        }
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to update note", r)
        return
    }
    writeJSON(w, http.StatusOK, note)
}

// PATCH /notes/{id} – частичное обновление
func (h *NoteHandlers) Patch(w http.ResponseWriter, r *http.Request) {
    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        writeError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", r)
        return
    }

    var req models.UpdateNoteRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body", r)
        return
    }
    // Валидация, если поле передано
    if req.Title != nil && !validateLength(*req.Title, 1, 255) {
        writeError(w, http.StatusBadRequest, "INVALID_TITLE", "title must be 1-255 characters", r)
        return
    }
    if req.Content != nil && !validateRequired(*req.Content) {
        writeError(w, http.StatusBadRequest, "INVALID_CONTENT", "content cannot be empty", r)
        return
    }

    note, err := h.repo.Patch(r.Context(), id, req)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            writeError(w, http.StatusNotFound, "NOT_FOUND", "note not found", r)
            return
        }
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to patch note", r)
        return
    }
    writeJSON(w, http.StatusOK, note)
}

// DELETE /notes/{id}
func (h *NoteHandlers) Delete(w http.ResponseWriter, r *http.Request) {
    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        writeError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", r)
        return
    }

    err = h.repo.Delete(r.Context(), id)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            writeError(w, http.StatusNotFound, "NOT_FOUND", "note not found", r)
            return
        }
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to delete note", r)
        return
    }
    w.WriteHeader(http.StatusNoContent)
}

// GET /notes/{id}/audit
func (h *NoteHandlers) GetAudit(w http.ResponseWriter, r *http.Request) {
    idStr := r.PathValue("id")
    id, err := strconv.ParseInt(idStr, 10, 64)
    if err != nil || id <= 0 {
        writeError(w, http.StatusBadRequest, "INVALID_ID", "id must be a positive integer", r)
        return
    }

    // Проверяем, существует ли заметка (опционально, но улучшает сообщение об ошибке)
    _, err = h.repo.GetByID(r.Context(), id)
    if errors.Is(err, sql.ErrNoRows) {
        writeError(w, http.StatusNotFound, "NOT_FOUND", "note not found", r)
        return
    }
    if err != nil {
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to check note existence", r)
        return
    }

    entries, err := h.repo.GetAuditByNoteID(r.Context(), id)
    if err != nil {
        writeError(w, http.StatusInternalServerError, "DB_ERROR", "failed to fetch audit log", r)
        return
    }

    writeJSON(w, http.StatusOK, entries)
}