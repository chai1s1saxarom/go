package main

import (
    "context"
    "log"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"

    "notesapi/auth"
    "notesapi/db"
    "notesapi/handlers"
    "notesapi/indexer"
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

    // Инициализация JWT с двумя ключами
    keyManager := auth.NewKeyManager(
        "my-very-secret-key-current",
        "my-very-secret-key-previous",
    )
    refreshStore := auth.NewRefreshStore()

    // Создаём индексер: 3 воркера, очередь на 5 задач
    idx := indexer.NewIndexer(database, 3, 5)
    idx.Start()

    // Передаём индексер в репозиторий
    noteRepo := repository.NewNoteRepository(database, idx)
    noteHandlers := handlers.NewNoteHandlers(noteRepo)
    authMiddleware := middleware.Auth(keyManager)

    mux := http.NewServeMux()
	mux.HandleFunc("GET /reports/slow", handlers.SlowHandler)
	mux.HandleFunc("GET /dashboard", handlers.DashboardHandler)
	mux.HandleFunc("GET /dashboard-errgroup", handlers.DashboardErrGroupHandler)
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

    // Обёртка для request_id
    wrappedMux := handlers.RequestIDMiddleware(mux)

    // Применяем таймаут ко всему роутеру (2 секунды)
    timeoutHandler := middleware.TimeoutMiddleware(2 * time.Second)(wrappedMux)

    srv := &http.Server{
        Addr:    ":8080",
        Handler: timeoutHandler, // используем обёрнутый handler с таймаутом
    }

    // Запуск HTTP-сервера в горутине
    go func() {
        log.Println("Server starting on :8080")
        if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatalf("listen: %s\n", err)
        }
    }()

    // Ожидание сигнала завершения
    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
    log.Println("Shutting down server...")

    // Graceful shutdown HTTP-сервера (5 секунд)
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    if err := srv.Shutdown(ctx); err != nil {
        log.Fatal("Server forced to shutdown:", err)
    }

    // Остановка индексёра (10 секунд на доработку задач)
    idx.Shutdown(10 * time.Second)

    log.Println("Server exited")
}