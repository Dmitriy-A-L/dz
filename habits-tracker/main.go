package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://habits_user:habits_pass@localhost:5432/habits_db?sslmode=disable"
	}

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	defer db.Close()

	log.Println("Подключение к PostgreSQL: OK")

	mux := http.NewServeMux()

	mux.HandleFunc("/habits", db.habitsHandler)
	mux.HandleFunc("/habits/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/done"):
			db.markDoneHandler(w, r)
		case strings.HasSuffix(path, "/entries"):
			db.entriesHandler(w, r)
		default:
			db.habitHandler(w, r)
		}
	})

	log.Println("Сервер запущен на :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("Сервер упал: %v", err)
	}
}
