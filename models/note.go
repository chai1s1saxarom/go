package models

import (
    "encoding/json"
    "time"
)

type AuditEntry struct {
    ID         int64           `json:"id"`
    EntityType string          `json:"entity_type"`
    EntityID   int64           `json:"entity_id"`
    Action     string          `json:"action"`
    OldValue   json.RawMessage `json:"old_value,omitempty"`
    NewValue   json.RawMessage `json:"new_value,omitempty"`
    UserID     string          `json:"user_id"`
    CreatedAt  time.Time       `json:"created_at"`
}

type Note struct {
    ID        int64     `json:"id"`
    Title     string    `json:"title"`
    Content   string    `json:"content"`
    UserID    int64     `json:"user_id"`
    WordCount int       `json:"word_count"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}

// CreateNoteRequest – тело запроса для создания и полного обновления
type CreateNoteRequest struct {
    Title   string `json:"title"`
    Content string `json:"content"`
}

// UpdateNoteRequest – частичное обновление (поля опциональны)
type UpdateNoteRequest struct {
    Title   *string `json:"title"`
    Content *string `json:"content"`
}

// ListNotesResponse – ответ со списком и курсором для следующей страницы
type ListNotesResponse struct {
    Items      []Note `json:"items"`
    NextCursor string `json:"next_cursor,omitempty"`
}