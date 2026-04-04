package repository

import (
    "context"
    "database/sql"
    "encoding/json"
    "errors"
    "fmt"
    "log"
    "strings"
    "time"

    "notesapi/indexer"
    "notesapi/models"
)

type NoteRepository struct {
    db      *sql.DB
    indexer *indexer.Indexer
}

func NewNoteRepository(db *sql.DB, idx *indexer.Indexer) *NoteRepository {
    return &NoteRepository{db: db, indexer: idx}
}

// CanEnqueue проверяет, есть ли место в очереди индексатора
func (r *NoteRepository) CanEnqueue() bool {
    if r.indexer == nil {
        return false
    }
    return r.indexer.CanEnqueue()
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

// Create – создаёт заметку и записывает аудит, после чего отправляет задачу на индексацию
func (r *NoteRepository) Create(ctx context.Context, req models.CreateNoteRequest, userID int64) (models.Note, error) {
    var note models.Note
    err := r.executeInTx(ctx, func(tx *sql.Tx) error {
        res, err := tx.ExecContext(ctx,
            "INSERT INTO notes (title, content, user_id) VALUES (?, ?, ?)",
            req.Title, req.Content, userID,
        )
        if err != nil {
            return err
        }
        id, err := res.LastInsertId()
        if err != nil {
            return err
        }
        row := tx.QueryRowContext(ctx,
            "SELECT id, title, content, user_id, word_count, created_at, updated_at FROM notes WHERE id = ?", id,
        )
        if err := row.Scan(&note.ID, &note.Title, &note.Content, &note.UserID, &note.WordCount, &note.CreatedAt, &note.UpdatedAt); err != nil {
            return err
        }
        newValJSON, _ := json.Marshal(note)
        _, err = tx.ExecContext(ctx,
            "INSERT INTO audit_log (entity_type, entity_id, action, new_value, user_id) VALUES (?, ?, ?, ?, ?)",
            "note", note.ID, "CREATE", newValJSON, fmt.Sprintf("%d", userID),
        )
        return err
    })
    if err == nil {
        // Отправляем задачу в очередь индексации (неблокирующе)
        if !r.indexer.Enqueue(indexer.IndexTask{NoteID: note.ID}) {
            log.Printf("WARNING: indexer queue full, note %d will not be indexed", note.ID)
        }
    }
    return note, err
}

// GetByID возвращает заметку, включая word_count
func (r *NoteRepository) GetByID(ctx context.Context, id int64) (models.Note, error) {
    var note models.Note
    row := r.db.QueryRowContext(ctx,
        "SELECT id, title, content, user_id, word_count, created_at, updated_at FROM notes WHERE id = ?", id,
    )
    err := row.Scan(&note.ID, &note.Title, &note.Content, &note.UserID, &note.WordCount, &note.CreatedAt, &note.UpdatedAt)
    if errors.Is(err, sql.ErrNoRows) {
        return note, err
    }
    return note, err
}

// GetOwnerID возвращает user_id владельца заметки
func (r *NoteRepository) GetOwnerID(ctx context.Context, noteID int64) (int64, error) {
    var ownerID int64
    err := r.db.QueryRowContext(ctx, "SELECT user_id FROM notes WHERE id = ?", noteID).Scan(&ownerID)
    if errors.Is(err, sql.ErrNoRows) {
        return 0, err
    }
    return ownerID, err
}

// Update – полное обновление заметки, пересчитывает word_count и отправляет задачу на индексацию
func (r *NoteRepository) Update(ctx context.Context, id int64, req models.CreateNoteRequest) (models.Note, error) {
    var updated models.Note
    err := r.executeInTx(ctx, func(tx *sql.Tx) error {
        var old models.Note
        row := tx.QueryRowContext(ctx, "SELECT id, title, content, user_id, word_count, created_at, updated_at FROM notes WHERE id = ? FOR UPDATE", id)
        if err := row.Scan(&old.ID, &old.Title, &old.Content, &old.UserID, &old.WordCount, &old.CreatedAt, &old.UpdatedAt); err != nil {
            return err
        }
        _, err := tx.ExecContext(ctx,
            "UPDATE notes SET title = ?, content = ? WHERE id = ?",
            req.Title, req.Content, id,
        )
        if err != nil {
            return err
        }
        row2 := tx.QueryRowContext(ctx, "SELECT id, title, content, user_id, word_count, created_at, updated_at FROM notes WHERE id = ?", id)
        if err := row2.Scan(&updated.ID, &updated.Title, &updated.Content, &updated.UserID, &updated.WordCount, &updated.CreatedAt, &updated.UpdatedAt); err != nil {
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
    if err == nil {
        if !r.indexer.Enqueue(indexer.IndexTask{NoteID: updated.ID}) {
            log.Printf("WARNING: indexer queue full, note %d will not be indexed", updated.ID)
        }
    }
    return updated, err
}

// Patch – частичное обновление заметки, пересчитывает word_count и отправляет задачу на индексацию
func (r *NoteRepository) Patch(ctx context.Context, id int64, req models.UpdateNoteRequest) (models.Note, error) {
    var updated models.Note
    err := r.executeInTx(ctx, func(tx *sql.Tx) error {
        var old models.Note
        row := tx.QueryRowContext(ctx, "SELECT id, title, content, user_id, word_count, created_at, updated_at FROM notes WHERE id = ? FOR UPDATE", id)
        if err := row.Scan(&old.ID, &old.Title, &old.Content, &old.UserID, &old.WordCount, &old.CreatedAt, &old.UpdatedAt); err != nil {
            return err
        }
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
        row2 := tx.QueryRowContext(ctx, "SELECT id, title, content, user_id, word_count, created_at, updated_at FROM notes WHERE id = ?", id)
        if err := row2.Scan(&updated.ID, &updated.Title, &updated.Content, &updated.UserID, &updated.WordCount, &updated.CreatedAt, &updated.UpdatedAt); err != nil {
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
    if err == nil && updated.ID != 0 {
        if !r.indexer.Enqueue(indexer.IndexTask{NoteID: updated.ID}) {
            log.Printf("WARNING: indexer queue full, note %d will not be indexed", updated.ID)
        }
    }
    return updated, err
}

// Delete – удаление заметки и запись аудита
func (r *NoteRepository) Delete(ctx context.Context, id int64) error {
    return r.executeInTx(ctx, func(tx *sql.Tx) error {
        var old models.Note
        row := tx.QueryRowContext(ctx, "SELECT id, title, content, user_id, word_count, created_at, updated_at FROM notes WHERE id = ? FOR UPDATE", id)
        if err := row.Scan(&old.ID, &old.Title, &old.Content, &old.UserID, &old.WordCount, &old.CreatedAt, &old.UpdatedAt); err != nil {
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

// ListByUser – получить заметки определённого пользователя с пагинацией
func (r *NoteRepository) ListByUser(ctx context.Context, userID int64, limit int, cursor string) ([]models.Note, string, error) {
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
        SELECT id, title, content, user_id, word_count, created_at, updated_at
        FROM notes
        WHERE user_id = ? AND (created_at, id) > (?, ?)
        ORDER BY created_at ASC, id ASC
        LIMIT ?
    `
    rows, err := r.db.QueryContext(ctx, query, userID, createdTime, id, limit+1)
    if err != nil {
        return nil, "", err
    }
    defer rows.Close()

    var notes []models.Note
    for rows.Next() {
        var n models.Note
        if err := rows.Scan(&n.ID, &n.Title, &n.Content, &n.UserID, &n.WordCount, &n.CreatedAt, &n.UpdatedAt); err != nil {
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

// ListAll – для администратора (возвращает все заметки с пагинацией)
func (r *NoteRepository) ListAll(ctx context.Context, limit int, cursor string) ([]models.Note, string, error) {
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
        SELECT id, title, content, user_id, word_count, created_at, updated_at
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
        if err := rows.Scan(&n.ID, &n.Title, &n.Content, &n.UserID, &n.WordCount, &n.CreatedAt, &n.UpdatedAt); err != nil {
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

// GetAuditByNoteID возвращает историю изменений для заметки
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