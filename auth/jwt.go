package auth

import (
    "errors"
    "fmt"
    "time"

    "github.com/golang-jwt/jwt/v5"
)

// Claims – кастомные утверждения
type Claims struct {
    UserID int64  `json:"user_id"`
    Role   string `json:"role"`
    jwt.RegisteredClaims
}

// KeyManager поддерживает ротацию ключей (текущий и предыдущий)
type KeyManager struct {
    currentKey  []byte
    previousKey []byte
}

func NewKeyManager(current, previous string) *KeyManager {
    return &KeyManager{
        currentKey:  []byte(current),
        previousKey: []byte(previous),
    }
}

// RotateKeys обновляет текущий ключ и сохраняет предыдущий
func (km *KeyManager) RotateKeys(newKey string) {
    km.previousKey = km.currentKey
    km.currentKey = []byte(newKey)
}

// VerifyToken проверяет подпись сначала текущим, затем предыдущим ключом
func (km *KeyManager) VerifyToken(tokenString string) (*Claims, error) {
    // Пробуем текущий ключ
    claims, err := verifyWithKey(tokenString, km.currentKey)
    if err == nil {
        return claims, nil
    }
    // Если не удалось и есть предыдущий ключ – пробуем его
    if km.previousKey != nil && len(km.previousKey) > 0 {
        claims, err = verifyWithKey(tokenString, km.previousKey)
        if err == nil {
            return claims, nil
        }
    }
    return nil, errors.New("invalid token signature or expired")
}

func verifyWithKey(tokenString string, secret []byte) (*Claims, error) {
    token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
        if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
            return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
        }
        return secret, nil
    })
    if err != nil {
        return nil, err
    }
    if claims, ok := token.Claims.(*Claims); ok && token.Valid {
        return claims, nil
    }
    return nil, errors.New("invalid token")
}

// GenerateAccessToken создаёт новый access токен (короткоживущий)
func (km *KeyManager) GenerateAccessToken(userID int64, role string, expiration time.Duration) (string, error) {
    claims := &Claims{
        UserID: userID,
        Role:   role,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiration)),
            Subject:   fmt.Sprintf("%d", userID),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
        },
    }
    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(km.currentKey)
}