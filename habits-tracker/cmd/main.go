package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"

	"habits-tracker/handler"
	"habits-tracker/middleware"
	"habits-tracker/repository"
	"habits-tracker/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

func connectDB(ctx context.Context) *pgxpool.Pool {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://habits_user:habits_pass@localhost:5432/habits_db?sslmode=disable"
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		log.Fatalf("Ошибка ping БД: %v", err)
	}
	return pool
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func main() {
	ctx := context.Background()
	db := connectDB(ctx)
	defer db.Close()

	log.Println("Подключение к PostgreSQL: OK")

	userRepo := repository.NewUserRepo(db)
	habitRepo := repository.NewHabitRepo(db)

	authSvc := service.NewAuthService(userRepo)
	habitSvc := service.NewHabitService(habitRepo)

	authH := handler.NewAuthHandler(authSvc)
	habitH := handler.NewHabitHandler(habitSvc)

	mux := http.NewServeMux()

	mux.HandleFunc("POST /auth/register", authH.Register)
	mux.HandleFunc("POST /auth/login", authH.Login)
	mux.HandleFunc("GET /health", healthHandler)

	mux.Handle("GET /habits",
		middleware.AuthMiddleware(http.HandlerFunc(habitH.GetAll)))
	mux.Handle("POST /habits",
		middleware.AuthMiddleware(http.HandlerFunc(habitH.Create)))
	mux.Handle("GET /habits/{id}",
		middleware.AuthMiddleware(http.HandlerFunc(habitH.GetByID)))
	mux.Handle("PUT /habits/{id}",
		middleware.AuthMiddleware(http.HandlerFunc(habitH.Update)))
	mux.Handle("DELETE /habits/{id}",
		middleware.AuthMiddleware(http.HandlerFunc(habitH.Delete)))
	mux.Handle("POST /habits/{id}/complete",
		middleware.AuthMiddleware(http.HandlerFunc(habitH.Complete)))
	mux.Handle("GET /habits/{id}/entries",
		middleware.AuthMiddleware(http.HandlerFunc(habitH.GetEntries)))

	log.Println("Сервер запущен на :8080")
	if err := http.ListenAndServe(":8080", middleware.LoggingMiddleware(mux)); err != nil {
		log.Fatalf("Сервер упал: %v", err)
	}
}
