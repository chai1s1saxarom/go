package handlers

import (
    "net/http"

    "notesapi/response"
    "golang.org/x/sync/errgroup"
)

// DashboardErrGroupHandler использует errgroup для управления конкурентными операциями.
func DashboardErrGroupHandler(w http.ResponseWriter, r *http.Request) {
    g, ctx := errgroup.WithContext(r.Context())

    var dbData, apiData, calcData string

    g.Go(func() error {
        var err error
        dbData, err = operation1(ctx)
        return err
    })
    g.Go(func() error {
        var err error
        apiData, err = operation2(ctx)
        return err
    })
    g.Go(func() error {
        var err error
        calcData, err = operation3(ctx)
        return err
    })

    if err := g.Wait(); err != nil {
        response.WriteError(w, http.StatusInternalServerError, "DASHBOARD_ERROR", err.Error(), getRequestID(r))
        return
    }

    writeJSON(w, http.StatusOK, map[string]string{
        "db":   dbData,
        "api":  apiData,
        "calc": calcData,
    })
}