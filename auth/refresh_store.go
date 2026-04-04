package auth

import (
    "sync"
    "time"
)

type RefreshToken struct {
    Token     string
    UserID    int64
    ExpiresAt time.Time
}

type RefreshStore struct {
    mu    sync.RWMutex
    store map[string]RefreshToken // token -> данные
}

func NewRefreshStore() *RefreshStore {
    return &RefreshStore{
        store: make(map[string]RefreshToken),
    }
}

func (rs *RefreshStore) Create(userID int64, ttl time.Duration) (string, error) {
    token := generateRandomString(40) // упрощённо, лучше использовать crypto/rand
    rs.mu.Lock()
    defer rs.mu.Unlock()
    rs.store[token] = RefreshToken{
        Token:     token,
        UserID:    userID,
        ExpiresAt: time.Now().Add(ttl),
    }
    return token, nil
}

func (rs *RefreshStore) Validate(token string) (int64, bool) {
    rs.mu.RLock()
    defer rs.mu.RUnlock()
    rt, ok := rs.store[token]
    if !ok || time.Now().After(rt.ExpiresAt) {
        return 0, false
    }
    return rt.UserID, true
}

func (rs *RefreshStore) Delete(token string) {
    rs.mu.Lock()
    defer rs.mu.Unlock()
    delete(rs.store, token)
}

// вспомогательная функция (в реальном проекте используйте crypto/rand)
func generateRandomString(n int) string {
    const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
    b := make([]byte, n)
    for i := range b {
        b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
    }
    return string(b)
}