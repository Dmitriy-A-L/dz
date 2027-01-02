package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"habits-tracker/repository"
)

type HabitRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type HabitService interface {
	GetAll(ctx context.Context, userID int64) ([]repository.Habit, error)
	GetByID(ctx context.Context, id, userID int64) (*repository.Habit, error)
	Create(ctx context.Context, userID int64, req HabitRequest) (*repository.Habit, error)
	Update(ctx context.Context, id, userID int64, req HabitRequest) (*repository.Habit, error)
	Delete(ctx context.Context, id, userID int64) error
	Complete(ctx context.Context, id, userID int64) error
	GetEntries(ctx context.Context, habitID, userID int64) ([]repository.HabitEntry, error)
}

type habitService struct {
	repo repository.HabitRepository
}

func NewHabitService(repo repository.HabitRepository) HabitService {
	return &habitService{repo: repo}
}

func (s *habitService) GetAll(ctx context.Context, userID int64) ([]repository.Habit, error) {
	habits, err := s.repo.GetAll(ctx, userID)
	if err != nil {
		return nil, err
	}
	if habits == nil {
		habits = []repository.Habit{}
	}
	return habits, nil
}

func (s *habitService) GetByID(ctx context.Context, id, userID int64) (*repository.Habit, error) {
	habit, err := s.repo.GetByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if habit == nil {
		return nil, repository.ErrNotFound
	}
	return habit, nil
}

func (s *habitService) Create(ctx context.Context, userID int64, req HabitRequest) (*repository.Habit, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	h := &repository.Habit{
		Name:        name,
		Description: strings.TrimSpace(req.Description),
	}
	if err := s.repo.Create(ctx, userID, h); err != nil {
		return nil, err
	}
	return h, nil
}

func (s *habitService) Update(ctx context.Context, id, userID int64, req HabitRequest) (*repository.Habit, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	h := &repository.Habit{
		Name:        name,
		Description: strings.TrimSpace(req.Description),
	}
	if err := s.repo.Update(ctx, id, userID, h); err != nil {
		return nil, err
	}
	return h, nil
}

func (s *habitService) Delete(ctx context.Context, id, userID int64) error {
	return s.repo.Delete(ctx, id, userID)
}

func (s *habitService) Complete(ctx context.Context, id, userID int64) error {
	return s.repo.Complete(ctx, id, userID)
}

func (s *habitService) GetEntries(ctx context.Context, habitID, userID int64) ([]repository.HabitEntry, error) {
	entries, err := s.repo.GetEntries(ctx, habitID, userID)
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []repository.HabitEntry{}
	}
	return entries, nil
}

func CompletionRate(entries []repository.HabitEntry, days int) float64 {
	if days <= 0 {
		return 0
	}
	set := make(map[string]bool)
	for _, e := range entries {
		set[e.DoneAt.Format("2006-01-02")] = true
	}

	done := 0
	for i := 0; i < days; i++ {
		date := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		if set[date] {
			done++
		}
	}
	return float64(done) / float64(days) * 100
}
