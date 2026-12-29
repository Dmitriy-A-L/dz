package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrAlreadyDone = errors.New("привычка уже отмечена сегодня")

type Habit struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Streak    int       `json:"streak"`
	CreatedAt time.Time `json:"created_at"`
}

type HabitEntry struct {
	ID      int       `json:"id"`
	HabitID int       `json:"habit_id"`
	DoneAt  time.Time `json:"done_at"`
}

type DB struct {
	pool *pgxpool.Pool
}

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

func (d *DB) GetAllHabits(ctx context.Context) ([]Habit, error) {
	query := `
		SELECT 
			h.id, 
			h.name, 
			CASE 
				WHEN MAX(e.done_at::date) >= CURRENT_DATE - INTERVAL '1 day' THEN h.streak
				ELSE 0 
			END AS streak,
			h.created_at
		FROM habits h
		LEFT JOIN habit_entries e ON e.habit_id = h.id
		GROUP BY h.id, h.name, h.streak, h.created_at
		ORDER BY h.created_at`

	rows, err := d.pool.Query(ctx, query)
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

func (d *DB) GetHabitByID(ctx context.Context, id int) (*Habit, error) {
	query := `
		SELECT 
			h.id, 
			h.name, 
			CASE 
				WHEN MAX(e.done_at::date) >= CURRENT_DATE - INTERVAL '1 day' THEN h.streak
				ELSE 0 
			END AS streak,
			h.created_at
		FROM habits h
		LEFT JOIN habit_entries e ON e.habit_id = h.id
		WHERE h.id = $1
		GROUP BY h.id, h.name, h.streak, h.created_at`

	var h Habit
	err := d.pool.QueryRow(ctx, query, id).Scan(&h.ID, &h.Name, &h.Streak, &h.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get habit by id: %w", err)
	}
	return &h, nil
}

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

func (d *DB) UpdateHabit(ctx context.Context, id int, name string) (*Habit, error) {
	var exists bool
	err := d.pool.QueryRow(ctx, "UPDATE habits SET name = $1 WHERE id = $2 RETURNING TRUE", name, id).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("update habit: %w", err)
	}
	return d.GetHabitByID(ctx, id)
}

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

func (d *DB) MarkDone(ctx context.Context, habitID int) (*HabitEntry, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var todayCount int
	err = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM habit_entries
         WHERE habit_id = $1 AND done_at::date = CURRENT_DATE`,
		habitID,
	).Scan(&todayCount)
	if err != nil {
		return nil, fmt.Errorf("check today entry: %w", err)
	}
	if todayCount > 0 {
		return nil, ErrAlreadyDone
	}

	var yesterdayCount int
	err = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM habit_entries
         WHERE habit_id = $1 AND done_at::date = CURRENT_DATE - INTERVAL '1 day'`,
		habitID,
	).Scan(&yesterdayCount)
	if err != nil {
		return nil, fmt.Errorf("check yesterday entry: %w", err)
	}

	var entry HabitEntry
	err = tx.QueryRow(ctx,
		"INSERT INTO habit_entries (habit_id) VALUES ($1) RETURNING id, habit_id, done_at",
		habitID,
	).Scan(&entry.ID, &entry.HabitID, &entry.DoneAt)
	if err != nil {
		return nil, fmt.Errorf("insert entry: %w", err)
	}

	if yesterdayCount > 0 {
		_, err = tx.Exec(ctx, "UPDATE habits SET streak = streak + 1 WHERE id = $1", habitID)
	} else {
		_, err = tx.Exec(ctx, "UPDATE habits SET streak = 1 WHERE id = $1", habitID)
	}
	if err != nil {
		return nil, fmt.Errorf("update streak: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}

	return &entry, nil
}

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
