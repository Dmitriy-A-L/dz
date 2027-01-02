package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound    = errors.New("привычка не найдена")
	ErrAlreadyDone = errors.New("привычка уже отмечена сегодня")
)

type Habit struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Streak      int       `json:"streak"`
	CreatedAt   time.Time `json:"created_at"`
}

type HabitEntry struct {
	ID      int64     `json:"id"`
	HabitID int64     `json:"habit_id"`
	DoneAt  time.Time `json:"done_at"`
}

type HabitRepository interface {
	GetAll(ctx context.Context, userID int64) ([]Habit, error)
	GetByID(ctx context.Context, id, userID int64) (*Habit, error)
	Create(ctx context.Context, userID int64, h *Habit) error
	Update(ctx context.Context, id, userID int64, h *Habit) error
	Delete(ctx context.Context, id, userID int64) error
	Complete(ctx context.Context, id, userID int64) error
	GetEntries(ctx context.Context, habitID, userID int64) ([]HabitEntry, error)
}

type habitRepo struct {
	pool *pgxpool.Pool
}

func NewHabitRepo(pool *pgxpool.Pool) HabitRepository {
	return &habitRepo{pool: pool}
}

func (r *habitRepo) GetAll(ctx context.Context, userID int64) ([]Habit, error) {
	query := `
		SELECT 
			h.id,
			h.user_id,
			h.name,
			h.description,
			CASE 
				WHEN MAX(e.done_at::date) >= CURRENT_DATE - INTERVAL '1 day' THEN h.streak
				ELSE 0 
			END AS streak,
			h.created_at
		FROM habits h
		LEFT JOIN habit_entries e ON e.habit_id = h.id
		WHERE h.user_id = $1
		GROUP BY h.id, h.user_id, h.name, h.description, h.streak, h.created_at
		ORDER BY h.created_at DESC`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var habits []Habit
	for rows.Next() {
		var h Habit
		if err := rows.Scan(&h.ID, &h.UserID, &h.Name, &h.Description, &h.Streak, &h.CreatedAt); err != nil {
			return nil, err
		}
		habits = append(habits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return habits, nil
}

func (r *habitRepo) GetByID(ctx context.Context, id, userID int64) (*Habit, error) {
	query := `
		SELECT 
			h.id,
			h.user_id,
			h.name,
			h.description,
			CASE 
				WHEN MAX(e.done_at::date) >= CURRENT_DATE - INTERVAL '1 day' THEN h.streak
				ELSE 0 
			END AS streak,
			h.created_at
		FROM habits h
		LEFT JOIN habit_entries e ON e.habit_id = h.id
		WHERE h.id = $1 AND h.user_id = $2
		GROUP BY h.id, h.user_id, h.name, h.description, h.streak, h.created_at`

	var h Habit
	err := r.pool.QueryRow(ctx, query, id, userID).Scan(
		&h.ID, &h.UserID, &h.Name, &h.Description, &h.Streak, &h.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (r *habitRepo) Create(ctx context.Context, userID int64, h *Habit) error {
	h.UserID = userID
	return r.pool.QueryRow(ctx,
		`INSERT INTO habits (user_id, name, description)
		 VALUES ($1, $2, $3)
		 RETURNING id, streak, created_at`,
		userID, h.Name, h.Description,
	).Scan(&h.ID, &h.Streak, &h.CreatedAt)
}

func (r *habitRepo) Update(ctx context.Context, id, userID int64, h *Habit) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE habits SET name = $1, description = $2 WHERE id = $3 AND user_id = $4`,
		h.Name, h.Description, id, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	updated, err := r.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if updated != nil {
		*h = *updated
	}
	return nil
}

func (r *habitRepo) Delete(ctx context.Context, id, userID int64) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM habits WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *habitRepo) Complete(ctx context.Context, id, userID int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var exists bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM habits WHERE id = $1 AND user_id = $2)`,
		id, userID,
	).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}

	var todayCount int
	err = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM habit_entries
		 WHERE habit_id = $1 AND done_at::date = CURRENT_DATE`,
		id,
	).Scan(&todayCount)
	if err != nil {
		return err
	}
	if todayCount > 0 {
		return ErrAlreadyDone
	}

	var yesterdayCount int
	err = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM habit_entries
		 WHERE habit_id = $1 AND done_at::date = CURRENT_DATE - INTERVAL '1 day'`,
		id,
	).Scan(&yesterdayCount)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO habit_entries (habit_id) VALUES ($1)`,
		id,
	)
	if err != nil {
		return err
	}

	if yesterdayCount > 0 {
		_, err = tx.Exec(ctx, `UPDATE habits SET streak = streak + 1 WHERE id = $1 AND user_id = $2`, id, userID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE habits SET streak = 1 WHERE id = $1 AND user_id = $2`, id, userID)
	}
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *habitRepo) GetEntries(ctx context.Context, habitID, userID int64) ([]HabitEntry, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM habits WHERE id = $1 AND user_id = $2)`,
		habitID, userID,
	).Scan(&exists)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}

	rows, err := r.pool.Query(ctx,
		`SELECT id, habit_id, done_at FROM habit_entries WHERE habit_id = $1 ORDER BY done_at DESC`,
		habitID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []HabitEntry
	for rows.Next() {
		var e HabitEntry
		if err := rows.Scan(&e.ID, &e.HabitID, &e.DoneAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}
