package main

import (
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "sync"
)

type Task struct {
    ID   int
    Data string
}

func worker(id int, tasks <-chan Task, wg *sync.WaitGroup) {
    defer wg.Done()
    for task := range tasks {
        hash := sha256.Sum256([]byte(task.Data))
        fmt.Printf("Worker %d: task %d hash = %s\n", id, task.ID, hex.EncodeToString(hash[:]))
    }
}

func main() {
    const numWorkers = 5
    tasks := make(chan Task, 10)
    var wg sync.WaitGroup

    // запуск воркеров
    for i := 1; i <= numWorkers; i++ {
        wg.Add(1)
        go worker(i, tasks, &wg)
    }

    // отправка задач
    for i := 1; i <= 20; i++ {
        tasks <- Task{ID: i, Data: fmt.Sprintf("task data %d", i)}
    }
    close(tasks) // сигнал, что задач больше не будет
    wg.Wait()    // ждём завершения всех воркеров
}