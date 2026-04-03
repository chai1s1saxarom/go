package repository

import (
    "context"
    "database/sql"
    "encoding/json"
    "errors"
    "fmt"
    "strings"
    "time"

    "notesapi/models"
)

type NoteRepository struct {
    db *sql.DB
}

func NewNoteRepository(db *sql.DB) *NoteRepository {
    return &NoteRepository{db: db}
}

// Create – создаёт заметку и записывает аудит в транзакции
func (r *NoteRepository) Create(ctx context.Context, req models.CreateNoteRequest) (models.Note, error) {
    var note models.Note
    err := r.executeInTx(ctx, func(tx *sql.Tx) error {
        res, err := tx.ExecContext(ctx,
            "INSERT INTO notes (title, content) VALUES (?, ?)",
            req.Title, req.Content,
        )
        if err != nil {
            return err
        }
        id, err := res.LastInsertId()
        if err != nil {
            return err
        }
        row := tx.QueryRowContext(ctx,
            "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ?", id,
        )
        if err := row.Scan(&note.ID, &note.Title, &note.Content, &note.CreatedAt, &note.UpdatedAt); err != nil {
            return err
        }
        newValJSON, _ := json.Marshal(note)
        _, err = tx.ExecContext(ctx,
            "INSERT INTO audit_log (entity_type, entity_id, action, new_value) VALUES (?, ?, ?, ?)",
            "note", note.ID, "CREATE", newValJSON,
        )
        return err
    })
    return note, err
}

// GetByID – возвращает заметку; если нет – возвращает sql.ErrNoRows
func (r *NoteRepository) GetByID(ctx context.Context, id int64) (models.Note, error) {
    var note models.Note
    row := r.db.QueryRowContext(ctx,
        "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ?", id,
    )
    err := row.Scan(&note.ID, &note.Title, &note.Content, &note.CreatedAt, &note.UpdatedAt)
    if errors.Is(err, sql.ErrNoRows) {
        return note, err
    }
    return note, err
}

// ListCursor – пагинация с курсором (cursor = "2026-03-03T10:00:00Z|123")
func (r *NoteRepository) ListCursor(ctx context.Context, limit int, cursor string) ([]models.Note, string, error) {
    var createdTime time.Time
    var id int64
    if cursor != "" {
        parts := strings.SplitN(cursor, "|", 2)
        if len(parts) != 2 {
            return nil, "", errors.New("invalid cursor format")
        }
        var err error
        createdTime, err = time.Parse(time.RFC3339, parts[0])
        if err != nil {
            return nil, "", errors.New("invalid cursor timestamp")
        }
        _, err = fmt.Sscanf(parts[1], "%d", &id)
        if err != nil || id <= 0 {
            return nil, "", errors.New("invalid cursor id")
        }
    }

    query := `
        SELECT id, title, content, created_at, updated_at
        FROM notes
        WHERE (created_at, id) > (?, ?)
        ORDER BY created_at ASC, id ASC
        LIMIT ?
    `
    rows, err := r.db.QueryContext(ctx, query, createdTime, id, limit+1)
    if err != nil {
        return nil, "", err
    }
    defer rows.Close()

    var notes []models.Note
    for rows.Next() {
        var n models.Note
        if err := rows.Scan(&n.ID, &n.Title, &n.Content, &n.CreatedAt, &n.UpdatedAt); err != nil {
            return nil, "", err
        }
        notes = append(notes, n)
    }

    var nextCursor string
    if len(notes) > limit {
        last := notes[limit-1]
        nextCursor = fmt.Sprintf("%s|%d", last.CreatedAt.Format(time.RFC3339), last.ID)
        notes = notes[:limit]
    }
    return notes, nextCursor, nil
}

// Update – полностью заменяет заметку (требует все поля), пишет аудит
func (r *NoteRepository) Update(ctx context.Context, id int64, req models.CreateNoteRequest) (models.Note, error) {
    var updated models.Note
    err := r.executeInTx(ctx, func(tx *sql.Tx) error {
        // Блокируем строку для чтения старой версии
        var old models.Note
        row := tx.QueryRowContext(ctx, "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ? FOR UPDATE", id)
        if err := row.Scan(&old.ID, &old.Title, &old.Content, &old.CreatedAt, &old.UpdatedAt); err != nil {
            return err
        }
        // Выполняем UPDATE
        _, err := tx.ExecContext(ctx,
            "UPDATE notes SET title = ?, content = ? WHERE id = ?",
            req.Title, req.Content, id,
        )
        if err != nil {
            return err
        }
        // Читаем обновлённую запись
        row2 := tx.QueryRowContext(ctx, "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ?", id)
        if err := row2.Scan(&updated.ID, &updated.Title, &updated.Content, &updated.CreatedAt, &updated.UpdatedAt); err != nil {
            return err
        }
        oldJSON, _ := json.Marshal(old)
        newJSON, _ := json.Marshal(updated)
        _, err = tx.ExecContext(ctx,
            "INSERT INTO audit_log (entity_type, entity_id, action, old_value, new_value) VALUES (?, ?, ?, ?, ?)",
            "note", id, "UPDATE", oldJSON, newJSON,
        )
        return err
    })
    return updated, err
}

// Patch – частичное обновление (только переданные поля)
func (r *NoteRepository) Patch(ctx context.Context, id int64, req models.UpdateNoteRequest) (models.Note, error) {
    var updated models.Note
    err := r.executeInTx(ctx, func(tx *sql.Tx) error {
        var old models.Note
        row := tx.QueryRowContext(ctx, "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ? FOR UPDATE", id)
        if err := row.Scan(&old.ID, &old.Title, &old.Content, &old.CreatedAt, &old.UpdatedAt); err != nil {
            return err
        }
        // Динамически строим SET
        updates := []string{}
        args := []interface{}{}
        if req.Title != nil {
            updates = append(updates, "title = ?")
            args = append(args, *req.Title)
        }
        if req.Content != nil {
            updates = append(updates, "content = ?")
            args = append(args, *req.Content)
        }
        if len(updates) == 0 {
            updated = old
            return nil
        }
        args = append(args, id)
        query := "UPDATE notes SET " + strings.Join(updates, ", ") + " WHERE id = ?"
        if _, err := tx.ExecContext(ctx, query, args...); err != nil {
            return err
        }
        row2 := tx.QueryRowContext(ctx, "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ?", id)
        if err := row2.Scan(&updated.ID, &updated.Title, &updated.Content, &updated.CreatedAt, &updated.UpdatedAt); err != nil {
            return err
        }
        oldJSON, _ := json.Marshal(old)
        newJSON, _ := json.Marshal(updated)
        _, err := tx.ExecContext(ctx,
            "INSERT INTO audit_log (entity_type, entity_id, action, old_value, new_value) VALUES (?, ?, ?, ?, ?)",
            "note", id, "PATCH", oldJSON, newJSON,
        )
        return err
    })
    return updated, err
}

// Delete – удаляет заметку и пишет аудит
func (r *NoteRepository) Delete(ctx context.Context, id int64) error {
    return r.executeInTx(ctx, func(tx *sql.Tx) error {
        var old models.Note
        row := tx.QueryRowContext(ctx, "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ? FOR UPDATE", id)
        if err := row.Scan(&old.ID, &old.Title, &old.Content, &old.CreatedAt, &old.UpdatedAt); err != nil {
            return err
        }
        if _, err := tx.ExecContext(ctx, "DELETE FROM notes WHERE id = ?", id); err != nil {
            return err
        }
        oldJSON, _ := json.Marshal(old)
        _, err := tx.ExecContext(ctx,
            "INSERT INTO audit_log (entity_type, entity_id, action, old_value) VALUES (?, ?, ?, ?)",
            "note", id, "DELETE", oldJSON,
        )
        return err
    })
}

// executeInTx – вспомогательный метод для выполнения операций в транзакции
func (r *NoteRepository) executeInTx(ctx context.Context, fn func(*sql.Tx) error) error {
    tx, err := r.db.BeginTx(ctx, nil)
    if err != nil {
        return err
    }
    if err := fn(tx); err != nil {
        tx.Rollback()
        return err
    }
    return tx.Commit()
}

func (r *NoteRepository) GetAuditByNoteID(ctx context.Context, noteID int64) ([]models.AuditEntry, error) {
    rows, err := r.db.QueryContext(ctx,
        `SELECT id, entity_type, entity_id, action, 
                COALESCE(old_value, 'null'), COALESCE(new_value, 'null'), 
                user_id, created_at
         FROM audit_log
         WHERE entity_type = 'note' AND entity_id = ?
         ORDER BY created_at DESC`,
        noteID,
    )
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var entries []models.AuditEntry
    for rows.Next() {
        var e models.AuditEntry
        var oldStr, newStr string
        if err := rows.Scan(&e.ID, &e.EntityType, &e.EntityID, &e.Action,
            &oldStr, &newStr, &e.UserID, &e.CreatedAt); err != nil {
            return nil, err
        }
        e.OldValue = json.RawMessage(oldStr)
        e.NewValue = json.RawMessage(newStr)
        entries = append(entries, e)
    }
    return entries, nil
}