package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Habit — привычка
type Habit struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Streak    int       `json:"streak"`
	CreatedAt time.Time `json:"created_at"`
}

// HabitEntry — отметка выполнения
type HabitEntry struct {
	ID      int       `json:"id"`
	HabitID int       `json:"habit_id"`
	DoneAt  time.Time `json:"done_at"`
}

// DB инкапсулирует пул соединений
type DB struct {
	pool *pgxpool.Pool
}

// NewDB создаёт новое соединение с БД
func NewDB(ctx context.Context, dsn string) (*DB, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &DB{pool: pool}, nil
}

func (d *DB) Close() {
	d.pool.Close()
}

// GetAllHabits возвращает все привычки
func (d *DB) GetAllHabits(ctx context.Context) ([]Habit, error) {
	rows, err := d.pool.Query(ctx,
		"SELECT id, name, streak, created_at FROM habits ORDER BY created_at",
	)
	if err != nil {
		return nil, fmt.Errorf("query habits: %w", err)
	}
	defer rows.Close()

	var habits []Habit
	for rows.Next() {
		var h Habit
		if err := rows.Scan(&h.ID, &h.Name, &h.Streak, &h.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan habit: %w", err)
		}
		habits = append(habits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}
	return habits, nil
}

// GetHabitByID возвращает привычку по id
func (d *DB) GetHabitByID(ctx context.Context, id int) (*Habit, error) {
	var h Habit
	err := d.pool.QueryRow(ctx,
		"SELECT id, name, streak, created_at FROM habits WHERE id = $1",
		id,
	).Scan(&h.ID, &h.Name, &h.Streak, &h.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil // не найдено — не ошибка
		}
		return nil, fmt.Errorf("get habit by id: %w", err)
	}
	return &h, nil
}

// CreateHabit добавляет новую привычку и возвращает её
func (d *DB) CreateHabit(ctx context.Context, name string) (*Habit, error) {
	var h Habit
	err := d.pool.QueryRow(ctx,
		"INSERT INTO habits (name) VALUES ($1) RETURNING id, name, streak, created_at",
		name,
	).Scan(&h.ID, &h.Name, &h.Streak, &h.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create habit: %w", err)
	}
	return &h, nil
}

// UpdateHabit обновляет имя привычки
func (d *DB) UpdateHabit(ctx context.Context, id int, name string) (*Habit, error) {
	var h Habit
	err := d.pool.QueryRow(ctx,
		"UPDATE habits SET name = $1 WHERE id = $2 RETURNING id, name, streak, created_at",
		name, id,
	).Scan(&h.ID, &h.Name, &h.Streak, &h.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("update habit: %w", err)
	}
	return &h, nil
}

// DeleteHabit удаляет привычку (и все её отметки — ON DELETE CASCADE)
func (d *DB) DeleteHabit(ctx context.Context, id int) (bool, error) {
	tag, err := d.pool.Exec(ctx,
		"DELETE FROM habits WHERE id = $1",
		id,
	)
	if err != nil {
		return false, fmt.Errorf("delete habit: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// MarkDone добавляет отметку и обновляет стрик
func (d *DB) MarkDone(ctx context.Context, habitID int) (*HabitEntry, error) {
	// Проверяем, нет ли уже отметки сегодня
	var count int
	err := d.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM habit_entries
         WHERE habit_id = $1 AND done_at::date = CURRENT_DATE`,
		habitID,
	).Scan(&count)
	if err != nil {
		return nil, fmt.Errorf("check today entry: %w", err)
	}
	if count > 0 {
		return nil, fmt.Errorf("привычка уже отмечена сегодня")
	}

	// Создаём отметку
	var entry HabitEntry
	err = d.pool.QueryRow(ctx,
		"INSERT INTO habit_entries (habit_id) VALUES ($1) RETURNING id, habit_id, done_at",
		habitID,
	).Scan(&entry.ID, &entry.HabitID, &entry.DoneAt)
	if err != nil {
		return nil, fmt.Errorf("insert entry: %w", err)
	}

	// Обновляем стрик
	_, err = d.pool.Exec(ctx,
		"UPDATE habits SET streak = streak + 1 WHERE id = $1",
		habitID,
	)
	if err != nil {
		return nil, fmt.Errorf("update streak: %w", err)
	}

	return &entry, nil
}

// GetEntries возвращает все отметки для привычки
func (d *DB) GetEntries(ctx context.Context, habitID int) ([]HabitEntry, error) {
	rows, err := d.pool.Query(ctx,
		"SELECT id, habit_id, done_at FROM habit_entries WHERE habit_id = $1 ORDER BY done_at DESC",
		habitID,
	)
	if err != nil {
		return nil, fmt.Errorf("query entries: %w", err)
	}
	defer rows.Close()

	var entries []HabitEntry
	for rows.Next() {
		var e HabitEntry
		if err := rows.Scan(&e.ID, &e.HabitID, &e.DoneAt); err != nil {
			return nil, fmt.Errorf("scan entry: %w", err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}
	return entries, nil
}
