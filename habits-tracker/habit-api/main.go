package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxHabitNameLen = 100
	maxStatsDays    = 3650
)

type Habit struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	CreatedAt string   `json:"created_at"`
	DoneAt    []string `json:"done_at"`
}

func (h *Habit) CurrentStreak() int {
	if len(h.DoneAt) == 0 {
		return 0
	}
	set := make(map[string]bool)
	for _, d := range h.DoneAt {
		set[d] = true
	}

	streak := 0
	for i := 0; ; i++ {
		date := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		if set[date] {
			streak++
		} else {
			if i == 0 {
				continue // не сбрасываем стрик, если сегодня ещё не отметили
			}
			break
		}
	}
	return streak
}

// CompletionRate считает процент выполнения за последние days дней без перебора календаря
func (h *Habit) CompletionRate(days int) float64 {
	if days <= 0 || len(h.DoneAt) == 0 {
		return 0
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	startDate := today.AddDate(0, 0, -(days - 1))

	seen := make(map[string]bool)
	done := 0

	for _, d := range h.DoneAt {
		if seen[d] {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02", d, now.Location())
		if err != nil {
			continue
		}
		if !t.Before(startDate) && !t.After(today) {
			seen[d] = true
			done++
		}
	}

	rate := float64(done) / float64(days) * 100
	return math.Round(rate*10) / 10
}

func (h *Habit) MarkDone(date string) {
	for _, d := range h.DoneAt {
		if d == date {
			return
		}
	}
	h.DoneAt = append(h.DoneAt, date)
}

type Server struct {
	mu       sync.RWMutex
	dataFile string
}

func NewServer(dataFile string) *Server {
	return &Server{dataFile: dataFile}
}

func (s *Server) loadHabits() ([]Habit, error) {
	data, err := os.ReadFile(s.dataFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []Habit{}, nil
		}
		return nil, err
	}
	var habits []Habit
	return habits, json.Unmarshal(data, &habits)
}

func (s *Server) saveHabits(habits []Habit) error {
	data, err := json.MarshalIndent(habits, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.dataFile, data, 0644)
}

func getNextID(habits []Habit) int {
	maxID := 0
	for _, h := range habits {
		if h.ID > maxID {
			maxID = h.ID
		}
	}
	return maxID + 1
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// GET /habits — список всех привычек
func (s *Server) handleGetHabits(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	habits, err := s.loadHabits()
	s.mu.RUnlock()

	if err != nil {
		writeError(w, http.StatusInternalServerError, "ошибка загрузки данных")
		return
	}

	type HabitResponse struct {
		ID        int    `json:"id"`
		Name      string `json:"name"`
		CreatedAt string `json:"created_at"`
		Streak    int    `json:"streak"`
	}

	resp := make([]HabitResponse, len(habits))
	for i, h := range habits {
		resp[i] = HabitResponse{
			ID:        h.ID,
			Name:      h.Name,
			CreatedAt: h.CreatedAt,
			Streak:    h.CurrentStreak(),
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// POST /habits — создать новую привычку
func (s *Server) handleCreateHabit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name обязателен")
		return
	}
	if utf8.RuneCountInString(req.Name) > maxHabitNameLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("name не должен превышать %d символов", maxHabitNameLen))
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	habits, err := s.loadHabits()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ошибка загрузки данных")
		return
	}

	newHabit := Habit{
		ID:        getNextID(habits),
		Name:      req.Name,
		CreatedAt: time.Now().Format("2006-01-02"),
		DoneAt:    []string{},
	}
	habits = append(habits, newHabit)

	if err := s.saveHabits(habits); err != nil {
		writeError(w, http.StatusInternalServerError, "ошибка сохранения")
		return
	}

	writeJSON(w, http.StatusCreated, newHabit)
}

// POST /habits/{id}/done — отметить выполнение привычки на сегодня
func (s *Server) handleMarkDone(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный ID")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	habits, err := s.loadHabits()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ошибка загрузки данных")
		return
	}

	today := time.Now().Format("2006-01-02")
	for i := range habits {
		if habits[i].ID == id {
			habits[i].MarkDone(today)
			if err := s.saveHabits(habits); err != nil {
				writeError(w, http.StatusInternalServerError, "ошибка сохранения")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"id":     habits[i].ID,
				"name":   habits[i].Name,
				"done":   today,
				"streak": habits[i].CurrentStreak(),
			})
			return
		}
	}

	writeError(w, http.StatusNotFound, "привычка не найдена")
}

// DELETE /habits/{id} — удалить привычку
func (s *Server) handleDeleteHabit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный ID")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	habits, err := s.loadHabits()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ошибка загрузки данных")
		return
	}

	newHabits := make([]Habit, 0, len(habits))
	deleted := false
	for _, h := range habits {
		if h.ID == id {
			deleted = true
			continue
		}
		newHabits = append(newHabits, h)
	}

	if !deleted {
		writeError(w, http.StatusNotFound, "привычка не найдена")
		return
	}

	if err := s.saveHabits(newHabits); err != nil {
		writeError(w, http.StatusInternalServerError, "ошибка сохранения")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GET /habits/{id}/stats?days=7 — статистика привычки за N дней
func (s *Server) handleGetStats(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный ID")
		return
	}

	days := 7
	if daysParam := r.URL.Query().Get("days"); daysParam != "" {
		days, err = strconv.Atoi(daysParam)
		if err != nil || days <= 0 || days > maxStatsDays {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("параметр days должен быть от 1 до %d", maxStatsDays))
			return
		}
	}

	s.mu.RLock()
	habits, err := s.loadHabits()
	s.mu.RUnlock()

	if err != nil {
		writeError(w, http.StatusInternalServerError, "ошибка загрузки данных")
		return
	}

	for _, h := range habits {
		if h.ID == id {
			writeJSON(w, http.StatusOK, map[string]any{
				"id":              h.ID,
				"name":            h.Name,
				"period_days":     days,
				"completion_rate": h.CompletionRate(days),
				"current_streak":  h.CurrentStreak(),
				"total_done":      len(h.DoneAt),
			})
			return
		}
	}

	writeError(w, http.StatusNotFound, "привычка не найдена")
}

func main() {
	srv := NewServer("habits.json")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /habits", srv.handleGetHabits)
	mux.HandleFunc("POST /habits", srv.handleCreateHabit)
	mux.HandleFunc("POST /habits/{id}/done", srv.handleMarkDone)
	mux.HandleFunc("DELETE /habits/{id}", srv.handleDeleteHabit)
	mux.HandleFunc("GET /habits/{id}/stats", srv.handleGetStats)

	fmt.Println("Трекер привычек запущен на :8080")
	fmt.Println("GET    http://localhost:8080/habits")
	fmt.Println("POST   http://localhost:8080/habits")
	fmt.Println("POST   http://localhost:8080/habits/{id}/done")
	fmt.Println("DELETE http://localhost:8080/habits/{id}")
	fmt.Println("GET    http://localhost:8080/habits/{id}/stats?days=7")

	if err := http.ListenAndServe(":8080", mux); err != nil {
		panic(err)
	}
}
