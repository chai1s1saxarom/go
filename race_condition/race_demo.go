package main

func main() {
    counter := 0
    for i := 0; i < 100; i++ {
        go func() {
            counter++
        }()
    }
    // даём горутинам время выполниться (плохой способ, но для демонстрации)
    // time.Sleep(time.Second) racedetector run race_demo.go
}