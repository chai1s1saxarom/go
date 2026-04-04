package handlers

import (
    "context"
    "net/http"
    "time"

    "notesapi/response"
)

func SlowOperation(ctx context.Context) error {
    steps := []time.Duration{1 * time.Second, 1 * time.Second, 1 * time.Second}
    for _, step := range steps {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case <-time.After(step):
        }
    }
    return nil
}

func SlowHandler(w http.ResponseWriter, r *http.Request) {
    err := SlowOperation(r.Context())
    if err != nil {
        response.WriteError(w, http.StatusServiceUnavailable, "OPERATION_CANCELLED", err.Error(), getRequestID(r))
        return
    }
    writeJSON(w, http.StatusOK, map[string]string{"status": "slow report generated"})
}