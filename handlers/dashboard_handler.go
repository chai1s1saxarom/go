package handlers

import (
    "context"
    "net/http"
    "time"

    "notesapi/response"
)

// operation1 имитирует запрос к БД
func operation1(ctx context.Context) (string, error) {
    select {
    case <-ctx.Done():
        return "", ctx.Err()
    case <-time.After(500 * time.Millisecond):
        return "db_data", nil
    }
}

// operation2 имитирует внешний вызов
func operation2(ctx context.Context) (string, error) {
    select {
    case <-ctx.Done():
        return "", ctx.Err()
    case <-time.After(800 * time.Millisecond):
        // иногда возвращаем ошибку для демонстрации
        // return "", errors.New("external API failed")
        return "api_data", nil
    }
}

// operation3 имитирует долгий расчёт
func operation3(ctx context.Context) (string, error) {
    select {
    case <-ctx.Done():
        return "", ctx.Err()
    case <-time.After(1 * time.Second):
        return "calc_result", nil
    }
}

// DashboardHandler – эндпоинт GET /dashboard
// Запускает три операции конкурентно. Если любая завершается с ошибкой,
// отменяет остальные через общий контекст.
func DashboardHandler(w http.ResponseWriter, r *http.Request) {
    ctx, cancel := context.WithCancel(r.Context())
    defer cancel()

    type result struct {
        name string
        data string
        err  error
    }

    results := make(chan result, 3)

    go func() {
        data, err := operation1(ctx)
        results <- result{"op1", data, err}
    }()
    go func() {
        data, err := operation2(ctx)
        results <- result{"op2", data, err}
    }()
    go func() {
        data, err := operation3(ctx)
        results <- result{"op3", data, err}
    }()

    var finalErr error
    collected := make(map[string]string)
    for i := 0; i < 3; i++ {
        res := <-results
        if res.err != nil {
            finalErr = res.err
            cancel()
            for j := i + 1; j < 3; j++ {
                <-results
            }
            break
        }
        collected[res.name] = res.data
    }

    if finalErr != nil {
        response.WriteError(w, http.StatusInternalServerError, "DASHBOARD_ERROR", finalErr.Error(), getRequestID(r))
        return
    }

    writeJSON(w, http.StatusOK, collected)
}