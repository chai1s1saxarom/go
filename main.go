package main

import (
    "log"
    "net/http"

    "notesapi/auth"
    "notesapi/db"
    "notesapi/handlers"
    "notesapi/middleware"
    "notesapi/repository"
)

func main() {
    dsn := "123:123@tcp(localhost:3306)/notesdb?parseTime=true&charset=utf8mb4"

    database, err := db.Connect(dsn)
    if err != nil {
        log.Fatal("Failed to connect to DB:", err)
    }
    defer database.Close()

    if err := db.InitTables(database); err != nil {
        log.Fatal("Failed to init tables:", err)
    }

    // Инициализация JWT с двумя ключами (текущий и предыдущий)
    keyManager := auth.NewKeyManager(
        "my-very-secret-key-current",   // текущий ключ
        "my-very-secret-key-previous",  // предыдущий (можно пустую строку)
    )
    refreshStore := auth.NewRefreshStore()

    noteRepo := repository.NewNoteRepository(database)
    noteHandlers := handlers.NewNoteHandlers(noteRepo)
    authMiddleware := middleware.Auth(keyManager)

    mux := http.NewServeMux()
    // Публичные
    mux.HandleFunc("POST /auth/login", handlers.LoginHandler(keyManager, refreshStore))
    mux.HandleFunc("POST /auth/refresh", handlers.RefreshHandler(keyManager, refreshStore))

    // Защищённые
	mux.HandleFunc("POST /notes", authMiddleware(noteHandlers.Create))
	mux.HandleFunc("GET /notes/{id}", authMiddleware(noteHandlers.GetByID))
	mux.HandleFunc("GET /notes", authMiddleware(noteHandlers.List))
	mux.HandleFunc("PUT /notes/{id}", authMiddleware(noteHandlers.Update))
	mux.HandleFunc("PATCH /notes/{id}", authMiddleware(noteHandlers.Patch))
	mux.HandleFunc("DELETE /notes/{id}", authMiddleware(middleware.RequireRole("admin")(noteHandlers.Delete)))
	mux.HandleFunc("GET /notes/{id}/audit", authMiddleware(noteHandlers.GetAudit))

    // Обёртка для request_id (если не хотите менять сигнатуру middleware)
    wrappedMux := handlers.RequestIDMiddleware(mux)
    log.Println("Server starting on :8080")
    if err := http.ListenAndServe(":8080", wrappedMux); err != nil {
        log.Fatal(err)
    }
}