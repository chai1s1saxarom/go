package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"context"
	//"time"

	"github.com/google/uuid"
)

// --- Модели данных ----------------------------------------------------------

type User struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Version int    `json:"version"` // для ETag
}

// Запрос на создание / полное обновление
type userRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Запрос на частичное обновление (все поля опциональны)
type userPatchRequest struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

// --- Конверт ошибок ---------------------------------------------------------

type errorEnvelope struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
	} `json:"error"`
}

func newErrorEnvelope(code, message, requestID string) errorEnvelope {
	return errorEnvelope{
		Error: struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		}{Code: code, Message: message, RequestID: requestID},
	}
}

// --- Вспомогательные функции валидации --------------------------------------

func validateRequired(s string) bool {
	return strings.TrimSpace(s) != ""
}

func validateLen(s string, min, max int) bool {
	length := len(strings.TrimSpace(s))
	return length >= min && length <= max
}

func validateEmail(email string) bool {
	if !validateRequired(email) {
		return false
	}
	at := strings.Index(email, "@")
	if at < 1 || at+1 >= len(email) {
		return false
	}
	dot := strings.LastIndex(email[at:], ".")
	return dot > 0 && dot < len(email[at:])-1
}

// --- Хранилище в памяти -----------------------------------------------------

type userStore struct {
	mu     sync.RWMutex
	users  map[int]User
	nextID int
}

func newUserStore() *userStore {
	return &userStore{
		users:  make(map[int]User),
		nextID: 1,
	}
}

func (s *userStore) Create(name, email string) User {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextID
	s.nextID++
	user := User{
		ID:      id,
		Name:    name,
		Email:   email,
		Version: 1,
	}
	s.users[id] = user
	return user
}

func (s *userStore) GetByID(id int) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	return u, ok
}

func (s *userStore) List() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]User, 0, len(s.users))
	for _, u := range s.users {
		result = append(result, u)
	}
	return result
}

// Update полностью заменяет пользователя, возвращает нового пользователя и успех.
func (s *userStore) Update(id int, name, email string, expectedVersion int) (User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	old, ok := s.users[id]
	if !ok {
		return User{}, false, nil
	}
	if old.Version != expectedVersion {
		return User{}, false, errors.New("version mismatch")
	}
	updated := User{
		ID:      id,
		Name:    name,
		Email:   email,
		Version: old.Version + 1,
	}
	s.users[id] = updated
	return updated, true, nil
}

// Patch обновляет только переданные поля.
func (s *userStore) Patch(id int, patch userPatchRequest, expectedVersion int) (User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	old, ok := s.users[id]
	if !ok {
		return User{}, false, nil
	}
	if old.Version != expectedVersion {
		return User{}, false, errors.New("version mismatch")
	}
	updated := old
	updated.Version = old.Version + 1
	if patch.Name != nil {
		updated.Name = *patch.Name
	}
	if patch.Email != nil {
		updated.Email = *patch.Email
	}
	s.users[id] = updated
	return updated, true, nil
}

func (s *userStore) Delete(id int, expectedVersion int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	old, ok := s.users[id]
	if !ok {
		return false, nil
	}
	if old.Version != expectedVersion {
		return false, errors.New("version mismatch")
	}
	delete(s.users, id)
	return true, nil
}

// --- HTTP-утилиты -----------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("failed to encode JSON: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message, requestID string) {
	env := newErrorEnvelope(code, message, requestID)
	writeJSON(w, status, env)
}

// --- Middleware request_id --------------------------------------------------

type contextKey string

const requestIDKey contextKey = "request_id"

func requestIDMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reqID := uuid.New().String()
		ctx := context.WithValue(r.Context(), requestIDKey, reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

func getRequestID(r *http.Request) string {
	if id, ok := r.Context().Value(requestIDKey).(string); ok {
		return id
	}
	return "unknown"
}

// --- Работа с ETag / If-Match -----------------------------------------------

// etag возвращает строку ETag для пользователя (с двойными кавычками)
func etag(user User) string {
	return fmt.Sprintf(`"%d"`, user.Version)
}

// parseIfMatch читает заголовок If-Match и возвращает ожидаемую версию.
// Возвращает (version, ok). ok=false если заголовок отсутствует или имеет неверный формат.
func parseIfMatch(r *http.Request) (int, bool) {
	ifMatch := r.Header.Get("If-Match")
	if ifMatch == "" {
		return 0, false
	}
	// Ожидаем значение вида "123" (с кавычками)
	if len(ifMatch) < 2 || ifMatch[0] != '"' || ifMatch[len(ifMatch)-1] != '"' {
		return 0, false
	}
	versionStr := ifMatch[1 : len(ifMatch)-1]
	version, err := strconv.Atoi(versionStr)
	if err != nil || version < 1 {
		return 0, false
	}
	return version, true
}

// requireIfMatch проверяет наличие и корректность If-Match.
// Возвращает (expectedVersion, ok). Если ok == false, то ответ уже отправлен.
func requireIfMatch(w http.ResponseWriter, r *http.Request, requestID string) (int, bool) {
	version, ok := parseIfMatch(r)
	if !ok {
		writeError(w, http.StatusPreconditionRequired, "IF_MATCH_REQUIRED",
			"If-Match header is required for this operation", requestID)
		return 0, false
	}
	return version, true
}

// --- Хендлеры ---------------------------------------------------------------

var store = newUserStore()

// GET /users
func listUsersHandler(w http.ResponseWriter, r *http.Request) {
	//requestID := getRequestID(r)
	users := store.List()
	writeJSON(w, http.StatusOK, users)
}

// GET /users/{id}
func getUserHandler(w http.ResponseWriter, r *http.Request) {
	requestID := getRequestID(r)
	idStr := r.PathValue("id")
	if idStr == "" {
		writeError(w, http.StatusBadRequest, "MISSING_ID", "user id is required", requestID)
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "user id must be a positive integer", requestID)
		return
	}
	user, ok := store.GetByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", fmt.Sprintf("user with id %d not found", id), requestID)
		return
	}
	w.Header().Set("ETag", etag(user))
	writeJSON(w, http.StatusOK, user)
}

// POST /users
func createUserHandler(w http.ResponseWriter, r *http.Request) {
	requestID := getRequestID(r)
	var req userRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body is not valid JSON", requestID)
		return
	}
	// валидация
	if !validateRequired(req.Name) {
		writeError(w, http.StatusBadRequest, "MISSING_NAME", "name is required", requestID)
		return
	}
	if !validateLen(req.Name, 2, 100) {
		writeError(w, http.StatusBadRequest, "INVALID_NAME_LENGTH", "name must be between 2 and 100 characters", requestID)
		return
	}
	if !validateRequired(req.Email) {
		writeError(w, http.StatusBadRequest, "MISSING_EMAIL", "email is required", requestID)
		return
	}
	if !validateEmail(req.Email) {
		writeError(w, http.StatusBadRequest, "INVALID_EMAIL", "email address is invalid", requestID)
		return
	}
	user := store.Create(req.Name, req.Email)
	w.Header().Set("ETag", etag(user))
	writeJSON(w, http.StatusCreated, user)
}

// PUT /users/{id}
func updateUserHandler(w http.ResponseWriter, r *http.Request) {
	requestID := getRequestID(r)
	// извлечение id
	idStr := r.PathValue("id")
	if idStr == "" {
		writeError(w, http.StatusBadRequest, "MISSING_ID", "user id is required", requestID)
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "user id must be a positive integer", requestID)
		return
	}
	// проверка If-Match
	expectedVersion, ok := requireIfMatch(w, r, requestID)
	if !ok {
		return
	}
	// декодирование тела
	var req userRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body is not valid JSON", requestID)
		return
	}
	// валидация
	if !validateRequired(req.Name) {
		writeError(w, http.StatusBadRequest, "MISSING_NAME", "name is required", requestID)
		return
	}
	if !validateLen(req.Name, 2, 100) {
		writeError(w, http.StatusBadRequest, "INVALID_NAME_LENGTH", "name must be between 2 and 100 characters", requestID)
		return
	}
	if !validateRequired(req.Email) {
		writeError(w, http.StatusBadRequest, "MISSING_EMAIL", "email is required", requestID)
		return
	}
	if !validateEmail(req.Email) {
		writeError(w, http.StatusBadRequest, "INVALID_EMAIL", "email address is invalid", requestID)
		return
	}
	updated, found, err := store.Update(id, req.Name, req.Email, expectedVersion)
	if err != nil {
		writeError(w, http.StatusPreconditionFailed, "PRECONDITION_FAILED",
			"resource was modified by another request", requestID)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", fmt.Sprintf("user with id %d not found", id), requestID)
		return
	}
	w.Header().Set("ETag", etag(updated))
	writeJSON(w, http.StatusOK, updated)
}

// PATCH /users/{id}
func patchUserHandler(w http.ResponseWriter, r *http.Request) {
	requestID := getRequestID(r)
	idStr := r.PathValue("id")
	if idStr == "" {
		writeError(w, http.StatusBadRequest, "MISSING_ID", "user id is required", requestID)
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "user id must be a positive integer", requestID)
		return
	}
	expectedVersion, ok := requireIfMatch(w, r, requestID)
	if !ok {
		return
	}
	var patch userPatchRequest
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body is not valid JSON", requestID)
		return
	}
	// валидация переданных полей (если переданы)
	if patch.Name != nil {
		if !validateRequired(*patch.Name) {
			writeError(w, http.StatusBadRequest, "MISSING_NAME", "name cannot be empty", requestID)
			return
		}
		if !validateLen(*patch.Name, 2, 100) {
			writeError(w, http.StatusBadRequest, "INVALID_NAME_LENGTH", "name must be between 2 and 100 characters", requestID)
			return
		}
	}
	if patch.Email != nil {
		if !validateRequired(*patch.Email) {
			writeError(w, http.StatusBadRequest, "MISSING_EMAIL", "email cannot be empty", requestID)
			return
		}
		if !validateEmail(*patch.Email) {
			writeError(w, http.StatusBadRequest, "INVALID_EMAIL", "email address is invalid", requestID)
			return
		}
	}
	updated, found, err := store.Patch(id, patch, expectedVersion)
	if err != nil {
		writeError(w, http.StatusPreconditionFailed, "PRECONDITION_FAILED",
			"resource was modified by another request", requestID)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", fmt.Sprintf("user with id %d not found", id), requestID)
		return
	}
	w.Header().Set("ETag", etag(updated))
	writeJSON(w, http.StatusOK, updated)
}

// DELETE /users/{id}
func deleteUserHandler(w http.ResponseWriter, r *http.Request) {
	requestID := getRequestID(r)
	idStr := r.PathValue("id")
	if idStr == "" {
		writeError(w, http.StatusBadRequest, "MISSING_ID", "user id is required", requestID)
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "user id must be a positive integer", requestID)
		return
	}
	expectedVersion, ok := requireIfMatch(w, r, requestID)
	if !ok {
		return
	}
	deleted, err := store.Delete(id, expectedVersion)
	if err != nil {
		writeError(w, http.StatusPreconditionFailed, "PRECONDITION_FAILED",
			"resource was modified by another request", requestID)
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", fmt.Sprintf("user with id %d not found", id), requestID)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Main -------------------------------------------------------------------

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users", requestIDMiddleware(listUsersHandler))
	mux.HandleFunc("GET /users/{id}", requestIDMiddleware(getUserHandler))
	mux.HandleFunc("POST /users", requestIDMiddleware(createUserHandler))
	mux.HandleFunc("PUT /users/{id}", requestIDMiddleware(updateUserHandler))
	mux.HandleFunc("PATCH /users/{id}", requestIDMiddleware(patchUserHandler))
	mux.HandleFunc("DELETE /users/{id}", requestIDMiddleware(deleteUserHandler))

	log.Println("Server starting on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}