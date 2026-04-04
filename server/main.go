package main

import (
    "context"
    "database/sql"
    "log"
    "net"
    "os"
    "os/signal"
    "syscall"
    "time"

    "github.com/google/uuid"
    "google.golang.org/grpc"
    "google.golang.org/grpc/codes"
    "google.golang.org/grpc/metadata"
    "google.golang.org/grpc/reflection"
    "google.golang.org/grpc/status"
    "google.golang.org/protobuf/types/known/timestamppb"

    "notesapi/auth"
    "notesapi/db"
    "notesapi/generated"
    "notesapi/indexer"
    "notesapi/models"
    "notesapi/repository"
)

type notesServer struct {
    generated.UnimplementedNotesServiceServer
    repo *repository.NoteRepository
}

func (s *notesServer) CreateNote(ctx context.Context, req *generated.CreateNoteRequest) (*generated.Note, error) {
    userID, ok := ctx.Value("user_id").(int64)
    if !ok {
        return nil, status.Error(codes.Unauthenticated, "user not authenticated")
    }

    createReq := models.CreateNoteRequest{
        Title:   req.Title,
        Content: req.Content,
    }
    note, err := s.repo.Create(ctx, createReq, userID)
    if err != nil {
        return nil, status.Error(codes.Internal, err.Error())
    }
    return convertNoteToProto(note), nil
}

func (s *notesServer) GetNote(ctx context.Context, req *generated.GetNoteRequest) (*generated.Note, error) {
    note, err := s.repo.GetByID(ctx, req.Id)
    if err == sql.ErrNoRows {
        return nil, status.Error(codes.NotFound, "note not found")
    }
    if err != nil {
        return nil, status.Error(codes.Internal, err.Error())
    }
    return convertNoteToProto(note), nil
}

func (s *notesServer) ListNotes(ctx context.Context, req *generated.ListNotesRequest) (*generated.ListNotesResponse, error) {
    userID, _ := ctx.Value("user_id").(int64)
    role, _ := ctx.Value("role").(string)

    var notes []models.Note
    var nextCursor string
    var err error

    limit := int(req.Limit)
    if limit <= 0 {
        limit = 20
    }

    if role == "admin" {
        notes, nextCursor, err = s.repo.ListAll(ctx, limit, req.Cursor)
    } else {
        notes, nextCursor, err = s.repo.ListByUser(ctx, userID, limit, req.Cursor)
    }
    if err != nil {
        return nil, status.Error(codes.Internal, err.Error())
    }

    resp := &generated.ListNotesResponse{NextCursor: nextCursor}
    for _, n := range notes {
        resp.Items = append(resp.Items, convertNoteToProto(n))
    }
    return resp, nil
}

func (s *notesServer) ListNotesStream(req *generated.ListNotesRequest, stream generated.NotesService_ListNotesStreamServer) error {
    ctx := stream.Context()
    userID, _ := ctx.Value("user_id").(int64)
    role, _ := ctx.Value("role").(string)

    limit := int(req.Limit)
    if limit <= 0 {
        limit = 10
    }
    cursor := req.Cursor

    for {
        var notes []models.Note
        var nextCursor string
        var err error

        if role == "admin" {
            notes, nextCursor, err = s.repo.ListAll(ctx, limit, cursor)
        } else {
            notes, nextCursor, err = s.repo.ListByUser(ctx, userID, limit, cursor)
        }
        if err != nil {
            return status.Error(codes.Internal, err.Error())
        }
        if len(notes) == 0 {
            break
        }
        for _, n := range notes {
            select {
            case <-ctx.Done():
                return ctx.Err()
            case <-time.After(500 * time.Millisecond):
                if err := stream.Send(convertNoteToProto(n)); err != nil {
                    return err
                }
            }
        }
        if nextCursor == "" {
            break
        }
        cursor = nextCursor
    }
    return nil
}

func convertNoteToProto(n models.Note) *generated.Note {
    return &generated.Note{
        Id:        n.ID,
        Title:     n.Title,
        Content:   n.Content,
        UserId:    n.UserID,
        WordCount: int32(n.WordCount),
        CreatedAt: timestamppb.New(n.CreatedAt),
        UpdatedAt: timestamppb.New(n.UpdatedAt),
    }
}

func requestIDInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
    md, ok := metadata.FromIncomingContext(ctx)
    var reqID string
    if ok {
        ids := md.Get("x-request-id")
        if len(ids) > 0 {
            reqID = ids[0]
        }
    }
    if reqID == "" {
        reqID = uuid.New().String()
    }
    ctx = context.WithValue(ctx, "request_id", reqID)
    return handler(ctx, req)
}

func authInterceptor(keyManager *auth.KeyManager) grpc.UnaryServerInterceptor {
    return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
        md, ok := metadata.FromIncomingContext(ctx)
        if !ok {
            return nil, status.Error(codes.Unauthenticated, "missing metadata")
        }
        tokens := md.Get("authorization")
        if len(tokens) == 0 {
            return nil, status.Error(codes.Unauthenticated, "missing token")
        }
        tokenString := tokens[0]
        if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
            tokenString = tokenString[7:]
        }
        // Используем правильный метод VerifyToken
        claims, err := keyManager.VerifyToken(tokenString)
        if err != nil {
            return nil, status.Error(codes.Unauthenticated, err.Error())
        }
        ctx = context.WithValue(ctx, "user_id", claims.UserID)
        ctx = context.WithValue(ctx, "role", claims.Role)
        return handler(ctx, req)
    }
}

func streamAuthInterceptor(keyManager *auth.KeyManager) grpc.StreamServerInterceptor {
    return func(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
        ctx := ss.Context()
        md, ok := metadata.FromIncomingContext(ctx)
        if !ok {
            return status.Error(codes.Unauthenticated, "missing metadata")
        }
        tokens := md.Get("authorization")
        if len(tokens) == 0 {
            return status.Error(codes.Unauthenticated, "missing token")
        }
        tokenString := tokens[0]
        if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
            tokenString = tokenString[7:]
        }
        claims, err := keyManager.VerifyToken(tokenString)
        if err != nil {
            return status.Error(codes.Unauthenticated, err.Error())
        }
        ctx = context.WithValue(ctx, "user_id", claims.UserID)
        ctx = context.WithValue(ctx, "role", claims.Role)
        wrapped := &wrappedStream{ServerStream: ss, ctx: ctx}
        return handler(srv, wrapped)
    }
}

type wrappedStream struct {
    grpc.ServerStream
    ctx context.Context
}

func (w *wrappedStream) Context() context.Context {
    return w.ctx
}

func main() {
    dsn := "123:123@tcp(localhost:3306)/notesdb?parseTime=true&charset=utf8mb4"
    database, err := db.Connect(dsn)
    if err != nil {
        log.Fatal("Failed to connect to DB:", err)
    }
    defer database.Close()

    if err := db.InitTables(database); err != nil {
        log.Fatal("Failed to init tables:", err)
    }

    keyManager := auth.NewKeyManager(
        "my-very-secret-key-current",
        "my-very-secret-key-previous",
    )

    idx := indexer.NewIndexer(database, 1, 2)
    idx.Start()
    defer idx.Shutdown(10 * time.Second)

    noteRepo := repository.NewNoteRepository(database, idx)

    grpcServer := grpc.NewServer(
        grpc.ChainUnaryInterceptor(
            requestIDInterceptor,
            authInterceptor(keyManager),
        ),
        grpc.ChainStreamInterceptor(
            streamAuthInterceptor(keyManager),
        ),
    )
    generated.RegisterNotesServiceServer(grpcServer, &notesServer{repo: noteRepo})
    reflection.Register(grpcServer)

    lis, err := net.Listen("tcp", ":50051")
    if err != nil {
        log.Fatal("Failed to listen:", err)
    }

    go func() {
        log.Println("gRPC server listening on :50051")
        if err := grpcServer.Serve(lis); err != nil {
            log.Fatalf("gRPC server failed: %v", err)
        }
    }()

    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
    log.Println("Shutting down gRPC server...")
    grpcServer.GracefulStop()
    log.Println("Server stopped")
}