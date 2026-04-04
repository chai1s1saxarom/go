package middleware

import (
    "context"
    "net/http"
    "time"
)

// TimeoutMiddleware добавляет к каждому запросу таймаут, используя context.WithTimeout.
func TimeoutMiddleware(timeout time.Duration) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            // Создаём контекст с таймаутом
            ctx, cancel := context.WithTimeout(r.Context(), timeout)
            defer cancel()

            // Прокидываем новый контекст в запрос
            r = r.WithContext(ctx)

            // Канал для отслеживания завершения хендлера
            done := make(chan struct{})
            go func() {
                defer close(done)
                next.ServeHTTP(w, r)
            }()

            select {
            case <-done:
                // Хендлер завершился вовремя
                return
            case <-ctx.Done():
                // Таймаут истёк
                w.WriteHeader(http.StatusGatewayTimeout)
                w.Write([]byte(`{"error":"request timeout"}`))
                return
            }
        })
    }
}