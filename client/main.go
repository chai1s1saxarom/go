package main

import (
    "context"
    "flag"
    "log"
    "time"

    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
    "google.golang.org/grpc/metadata"

    "notesapi/generated"
)

func main() {
    var (
        action  = flag.String("action", "create", "create, get, list, stream")
        title   = flag.String("title", "", "note title")
        content = flag.String("content", "", "note content")
        id      = flag.Int64("id", 0, "note id")
        limit   = flag.Int("limit", 10, "limit for list")
        timeout = flag.Duration("timeout", 2*time.Second, "request timeout")
        token   = flag.String("token", "", "JWT access token (obtained from /auth/login)")
    )
    flag.Parse()

    if *token == "" {
        log.Fatal("token is required. Get it via: curl -X POST http://localhost:8080/auth/login -H 'Content-Type: application/json' -d '{\"username\":\"user1\",\"password\":\"pass1\"}'")
    }

    conn, err := grpc.Dial("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        log.Fatal(err)
    }
    defer conn.Close()
    client := generated.NewNotesServiceClient(conn)

    // Добавляем Bearer prefix, если его нет
    tokenValue := *token
    if len(tokenValue) > 7 && tokenValue[:7] == "Bearer " {
        tokenValue = tokenValue[7:]
    }
    md := metadata.Pairs("authorization", "Bearer "+tokenValue, "x-request-id", "cli-123")
    ctx := metadata.NewOutgoingContext(context.Background(), md)

    // Устанавливаем дедлайн / таймаут
    ctx, cancel := context.WithTimeout(ctx, *timeout)
    defer cancel()

    switch *action {
    case "create":
        if *title == "" || *content == "" {
            log.Fatal("title and content required")
        }
        resp, err := client.CreateNote(ctx, &generated.CreateNoteRequest{Title: *title, Content: *content})
        if err != nil {
            log.Fatal(err)
        }
        log.Printf("Created note: %+v", resp)

    case "get":
        if *id == 0 {
            log.Fatal("id required")
        }
        resp, err := client.GetNote(ctx, &generated.GetNoteRequest{Id: *id})
        if err != nil {
            log.Fatal(err)
        }
        log.Printf("Note: %+v", resp)

    case "list":
        resp, err := client.ListNotes(ctx, &generated.ListNotesRequest{Limit: int32(*limit)})
        if err != nil {
            log.Fatal(err)
        }
        log.Printf("List: %+v", resp)

    case "stream":
        stream, err := client.ListNotesStream(ctx, &generated.ListNotesRequest{Limit: int32(*limit)})
        if err != nil {
            log.Fatal(err)
        }
        for {
            note, err := stream.Recv()
            if err != nil {
                log.Printf("Stream finished: %v", err)
                break
            }
            log.Printf("Received note: id=%d title=%s", note.Id, note.Title)
        }
    default:
        log.Fatalf("unknown action: %s", *action)
    }
}