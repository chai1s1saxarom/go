package main

import (
    "encoding/json"
    "net/http"
    "sync"
    "time"
)

func handler(w http.ResponseWriter, r *http.Request) {
    type result struct {
        DB   string `json:"db"`
        API  string `json:"api"`
    }
    var res result
    var wg sync.WaitGroup
    wg.Add(2)

    // имитация запроса к БД
    go func() {
        defer wg.Done()
        time.Sleep(50 * time.Millisecond)
        res.DB = "db result"
    }()

    // имитация внешнего вызова
    go func() {
        defer wg.Done()
        time.Sleep(70 * time.Millisecond)
        res.API = "api result"
    }()

    wg.Wait()
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(res)
}

func main() {
    http.HandleFunc("/", handler)
    http.ListenAndServe(":8080", nil)
}