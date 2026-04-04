package indexer

import (
    "database/sql"
    "log"
    "strings"
    "sync"
    "time"
)

type IndexTask struct {
    NoteID int64
}

type Indexer struct {
    queue       chan IndexTask
    workers     int
    wg          sync.WaitGroup
    db          *sql.DB
    stopCh      chan struct{}
    maxQueueSize int
}

func NewIndexer(db *sql.DB, workers int, maxQueueSize int) *Indexer {
    return &Indexer{
        queue:        make(chan IndexTask, maxQueueSize),
        workers:      workers,
        db:           db,
        stopCh:       make(chan struct{}),
        maxQueueSize: maxQueueSize,
    }
}

// Start запускает воркеров
func (idx *Indexer) Start() {
    for i := 0; i < idx.workers; i++ {
        idx.wg.Add(1)
        go idx.worker()
    }
    log.Printf("Indexer started with %d workers, queue size %d", idx.workers, idx.maxQueueSize)
}

// Enqueue добавляет задачу, если очередь не переполнена. Возвращает true, если задача принята.
func (idx *Indexer) Enqueue(task IndexTask) bool {
    select {
    case idx.queue <- task:
        return true
    default:
        // очередь заполнена
        return false
    }
}

// worker обрабатывает задачи
func (idx *Indexer) worker() {
    defer idx.wg.Done()
    for {
        select {
        case task, ok := <-idx.queue:
            if !ok {
                return
            }
            idx.processTask(task)
        case <-idx.stopCh:
            return
        }
    }
}

func (idx *Indexer) processTask(task IndexTask) {
    // Имитация долгой операции (можно заменить на time.Sleep)
    time.Sleep(100 * time.Millisecond)

    // Получаем заметку из БД
    var content string
    err := idx.db.QueryRow("SELECT content FROM notes WHERE id = ?", task.NoteID).Scan(&content)
    if err != nil {
        log.Printf("Indexer: failed to fetch note %d: %v", task.NoteID, err)
        return
    }

    // Подсчёт слов (разбиваем по пробелам, пунктуация упрощённо)
    words := strings.Fields(content)
    wordCount := len(words)

    // Обновляем колонку word_count
    _, err = idx.db.Exec("UPDATE notes SET word_count = ? WHERE id = ?", wordCount, task.NoteID)
    if err != nil {
        log.Printf("Indexer: failed to update word_count for note %d: %v", task.NoteID, err)
    } else {
        log.Printf("Indexer: note %d indexed, words=%d", task.NoteID, wordCount)
    }
}
func (idx *Indexer) CanEnqueue() bool {
    return len(idx.queue) < cap(idx.queue)
}
// Shutdown останавливает приём новых задач и дожидается завершения текущих.
func (idx *Indexer) Shutdown(timeout time.Duration) {
    close(idx.stopCh)      // сигнал воркерам остановиться (необязательно, но помогает)
    close(idx.queue)       // закрываем канал, воркеры дочитают оставшиеся задачи
    done := make(chan struct{})
    go func() {
        idx.wg.Wait()
        close(done)
    }()
    select {
    case <-done:
        log.Println("Indexer gracefully stopped")
    case <-time.After(timeout):
        log.Println("Indexer shutdown timeout, forcing exit")
    }
}