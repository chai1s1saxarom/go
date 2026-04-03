package main

import (
    "log"
    "net/http"

    "notesapi/db"
    "notesapi/handlers"
    "notesapi/repository"
)

func main() {
    // DSN (можно вынести в переменные окружения)
    dsn := "123:123@tcp(localhost:3306)/notesdb?parseTime=true&charset=utf8mb4"

    database, err := db.Connect(dsn)
    if err != nil {
        log.Fatal("Failed to connect to DB:", err)
    }
    defer database.Close()

    if err := db.InitTables(database); err != nil {
        log.Fatal("Failed to init tables:", err)
    }

    noteRepo := repository.NewNoteRepository(database)
    noteHandlers := handlers.NewNoteHandlers(noteRepo)

    mux := http.NewServeMux()
    // REST endpoints
    mux.HandleFunc("POST /notes", noteHandlers.Create)
    mux.HandleFunc("GET /notes/{id}", noteHandlers.GetByID)
    mux.HandleFunc("GET /notes", noteHandlers.List)
    mux.HandleFunc("PUT /notes/{id}", noteHandlers.Update)   // полное обновление
    mux.HandleFunc("PATCH /notes/{id}", noteHandlers.Patch)  // частичное
    mux.HandleFunc("DELETE /notes/{id}", noteHandlers.Delete)
	mux.HandleFunc("GET /notes/{id}/audit", noteHandlers.GetAudit)
    log.Println("Server starting on :8080")
    if err := http.ListenAndServe(":8080", mux); err != nil {
        log.Fatal(err)
    }
}