package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (d *DB) habitsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		habits, err := d.GetAllHabits(r.Context())
		if err != nil {
			log.Printf("GetAllHabits error: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if habits == nil {
			habits = []Habit{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(habits)

	case http.MethodPost:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, http.StatusBadRequest, "name is required")
			return
		}
		habit, err := d.CreateHabit(r.Context(), strings.TrimSpace(req.Name))
		if err != nil {
			log.Printf("CreateHabit error: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(habit)

	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (d *DB) habitHandler(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/habits/"), "/")
	id, err := strconv.Atoi(parts[0])
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	switch r.Method {
	case http.MethodGet:
		habit, err := d.GetHabitByID(r.Context(), id)
		if err != nil {
			log.Printf("GetHabitByID error: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if habit == nil {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(habit)

	case http.MethodPut:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, http.StatusBadRequest, "name is required")
			return
		}
		habit, err := d.UpdateHabit(r.Context(), id, strings.TrimSpace(req.Name))
		if err != nil {
			log.Printf("UpdateHabit error: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if habit == nil {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(habit)

	case http.MethodDelete:
		deleted, err := d.DeleteHabit(r.Context(), id)
		if err != nil {
			log.Printf("DeleteHabit error: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if !deleted {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func CompletionRate(entries []HabitEntry, days int) float64 {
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

func (d *DB) markDoneHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/habits/"), "/")
	id, err := strconv.Atoi(parts[0])
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	habit, err := d.GetHabitByID(r.Context(), id)
	if err != nil {
		log.Printf("GetHabitByID error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if habit == nil {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}

	entry, err := d.MarkDone(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrAlreadyDone) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("MarkDone error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(entry)
}

func (d *DB) entriesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/habits/"), "/")
	id, err := strconv.Atoi(parts[0])
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	entries, err := d.GetEntries(r.Context(), id)
	if err != nil {
		log.Printf("GetEntries error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if entries == nil {
		entries = []HabitEntry{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}
