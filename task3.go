package main

import (
	"fmt"
	"strings"
)

func encryptWord(word string) string {
	if len(word) <= 1 {
		return word
	}
	
	firstChar := string(word[0])
	rest := word[1:]
	
	runes := []rune(rest)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	
	return firstChar + string(runes)
}

func encryptPhrase(phrase string) string {
	words := strings.Fields(phrase)
	if len(words) == 0 {
		return ""
	}
	
	encryptedWords := make([]string, len(words))
	for i, word := range words {
		encryptedWords[i] = encryptWord(word)
	}
	
	return strings.Join(encryptedWords, " ")
}

func main() {
	phrases := []string{
		"Pepe Schnele is a legend",
		"Hello World",
		"Go programming",
	}
	
	for _, phrase := range phrases {
		encrypted := encryptPhrase(phrase)
		fmt.Printf("Исходная:  \"%s\"\n", phrase)
		fmt.Printf("Шифр:      \"%s\"\n\n", encrypted)
	}
}