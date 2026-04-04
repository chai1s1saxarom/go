package main

import (
    "fmt"
    "github.com/golang-jwt/jwt/v5"
)

func main() {
    tokenString := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoxLCJyb2xlIjoidXNlciIsInN1YiI6IjEiLCJleHAiOjE3NzUyNjM5MjUsImlhdCI6MTc3NTI2MDMyNX0.yM7wO6EZcz8Tgtx1D-W2X9nERWJWdfPgICPE87b4iYo"
    secret := "my-very-secret-key-current" // тот же ключ, что в KeyManager

    token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
        if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
            return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
        }
        return []byte(secret), nil
    })

    if err != nil {
        fmt.Println("Token validation error:", err)
    } else if token.Valid {
        fmt.Println("Token is valid")
    } else {
        fmt.Println("Token is invalid")
    }
}