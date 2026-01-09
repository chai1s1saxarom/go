package main

import "fmt"

type PepeSchnele struct {
    Speed    int
    Charisma int
    Wisdom   int
}

func NewPepeSchnele(speed, charisma, wisdom int) *PepeSchnele {
    return &PepeSchnele{
        Speed:    speed,
        Charisma: charisma,
        Wisdom:   wisdom,
    }
}

func (p *PepeSchnele) GetRating() int {
    return (p.Speed * 2) + (p.Charisma * 3) + p.Wisdom
}

func (p *PepeSchnele) String() string {
    return fmt.Sprintf("Пепе Шнеле [Скорость: %d, Харизма: %d, Мудрость: %d] | Рейтинг: %d",
        p.Speed, p.Charisma, p.Wisdom, p.GetRating())
}

func main() {
    pepe1 := NewPepeSchnele(10, 8, 12)
    pepe2 := NewPepeSchnele(8, 10, 15)
    
    fmt.Println(pepe1)
    fmt.Println(pepe2)
    
    rating1 := pepe1.GetRating()
    rating2 := pepe2.GetRating()
    
    fmt.Printf("\nСравнение рейтингов:\n")
    fmt.Printf("Пепе 1: %d\n", rating1)
    fmt.Printf("Пепе 2: %d\n", rating2)
    
    if rating1 > rating2 {
        fmt.Println("Первый Пепе Шнеле имеет более высокий рейтинг")
    } else if rating2 > rating1 {
        fmt.Println("Второй Пепе Шнеле имеет более высокий рейтинг")
    } else {
        fmt.Println("Рейтинги равны")
    }
}