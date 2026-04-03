package db

import (
    "database/sql"
    "log"
    "time"

    _ "github.com/go-sql-driver/mysql"
)

// Connect устанавливает соединение с БД и выполняет ping
func Connect(dsn string) (*sql.DB, error) {
    db, err := sql.Open("mysql", dsn)
    if err != nil {
        return nil, err
    }
    db.SetMaxOpenConns(25)
    db.SetMaxIdleConns(5)
    db.SetConnMaxLifetime(5 * time.Minute)

    // Пинг БД
    if err := db.Ping(); err != nil {
        return nil, err
    }
    log.Println("Database connected and pinged successfully")
    return db, nil
}

// InitTables создаёт необходимые таблицы, если они не существуют
func InitTables(db *sql.DB) error {
    // Таблица заметок
    notesTable := `
    CREATE TABLE IF NOT EXISTS notes (
        id BIGINT AUTO_INCREMENT PRIMARY KEY,
        title VARCHAR(255) NOT NULL,
        content TEXT NOT NULL,
        created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
        INDEX idx_created_at_id (created_at, id)
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
    `
    if _, err := db.Exec(notesTable); err != nil {
        return err
    }

    // Таблица аудита
    auditTable := `
    CREATE TABLE IF NOT EXISTS audit_log (
        id BIGINT AUTO_INCREMENT PRIMARY KEY,
        entity_type VARCHAR(50) NOT NULL,
        entity_id BIGINT NOT NULL,
        action VARCHAR(20) NOT NULL,
        old_value JSON NULL,
        new_value JSON NULL,
        user_id VARCHAR(100) DEFAULT 'system',
        created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
        INDEX idx_entity (entity_type, entity_id)
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
    `
    if _, err := db.Exec(auditTable); err != nil {
        return err
    }
    log.Println("Tables initialized")
    return nil
}