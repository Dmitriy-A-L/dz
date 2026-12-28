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

	// 1. Накатываем миграции перед запуском сервера (если функция runMigrations уже добавлена)
	// if err := runMigrations(dsn); err != nil {
	// 	log.Fatalf("Ошибка миграций БД: %v", err)
	// }

	// 2. Подключаем пул соединений к PostgreSQL
	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	defer db.Close()

	log.Println("Подключение к PostgreSQL: OK")

	// 3. Настраиваем маршруты HTTP-сервера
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
