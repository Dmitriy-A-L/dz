package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

type Habit struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	CreatedAt   string   `json:"created_at"`
	DoneAt      []string `json:"done_at"`
	Description string   `json:"description,omitempty"`
}

func loadHabits(filename string) ([]Habit, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return []Habit{}, nil
		}
		return nil, err
	}
	var habits []Habit
	if err := json.Unmarshal(data, &habits); err != nil {
		return nil, err
	}
	return habits, nil
}

func saveHabits(filename string, habits []Habit) error {
	data, err := json.MarshalIndent(habits, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filename, data, 0644)
}

func (h *Habit) MarkDone(date string) {
	for _, d := range h.DoneAt {
		if d == date {
			return
		}
	}
	h.DoneAt = append(h.DoneAt, date)
}

func (h *Habit) CurrentStreak() int {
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
				continue
			}
			break
		}
	}
	return streak
}

func (h *Habit) CompletionRate(days int) float64 {
	if days <= 0 {
		return 0
	}
	set := make(map[string]bool)
	for _, d := range h.DoneAt {
		set[d] = true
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

// getNextID находит максимальный ID, чтобы избежать дубликатов после удаления
func getNextID(habits []Habit) int {
	maxID := 0
	for _, h := range habits {
		if h.ID > maxID {
			maxID = h.ID
		}
	}
	return maxID + 1
}

func main() {
	const filename = "habits.json"
	habits, err := loadHabits(filename)
	if err != nil {
		fmt.Println("Ошибка загрузки:", err)
		os.Exit(1)
	}

	scanner := bufio.NewScanner(os.Stdin)
	nextID := getNextID(habits)

	for {
		fmt.Println("\n=== Трекер привычек ===")
		fmt.Println("1 — Добавить привычку")
		fmt.Println("2 — Список привычек")
		fmt.Println("3 — Отметить выполнение")
		fmt.Println("4 — Удалить привычку")
		fmt.Println("5 — Статистика за период")
		fmt.Println("0 — Выйти")
		fmt.Print("Выбор: ")

		if !scanner.Scan() {
			break
		}
		choice := strings.TrimSpace(scanner.Text())

		switch choice {
		case "1":
			fmt.Print("Название привычки: ")
			scanner.Scan()
			name := strings.TrimSpace(scanner.Text())
			if name == "" {
				fmt.Println("Название не может быть пустым")
				continue
			}

			fmt.Print("Описание (необязательно, Enter — пропустить): ")
			scanner.Scan()
			description := strings.TrimSpace(scanner.Text())

			h := Habit{
				ID:          nextID,
				Name:        name,
				CreatedAt:   time.Now().Format("2006-01-02"),
				DoneAt:      []string{},
				Description: description,
			}
			habits = append(habits, h)
			nextID++
			if err := saveHabits(filename, habits); err != nil {
				fmt.Println("Ошибка сохранения:", err)
			} else {
				fmt.Printf("Привычка «%s» добавлена!\n", name)
			}

		case "2":
			if len(habits) == 0 {
				fmt.Println("Пока нет привычек. Добавь первую!")
				continue
			}
			fmt.Println("\nТвои привычки:")
			for _, h := range habits {
				fmt.Printf("  [%d] %s — стрик: %d дн., за неделю: %.0f%%\n",
					h.ID, h.Name, h.CurrentStreak(), h.CompletionRate(7))
			}

		case "3":
			if len(habits) == 0 {
				fmt.Println("Нет привычек для отметки")
				continue
			}
			fmt.Println("Выбери привычку (введи ID):")
			for _, h := range habits {
				fmt.Printf("  [%d] %s\n", h.ID, h.Name)
			}
			fmt.Print("ID: ")
			scanner.Scan()
			var id int
			fmt.Sscan(scanner.Text(), &id)

			found := false
			for i := range habits {
				if habits[i].ID == id {
					today := time.Now().Format("2006-01-02")
					habits[i].MarkDone(today)
					if err := saveHabits(filename, habits); err != nil {
						fmt.Println("Ошибка сохранения:", err)
					} else {
						fmt.Printf("Привычка «%s» отмечена на %s!\n", habits[i].Name, today)
						fmt.Printf("Текущий стрик: %d дн. (за неделю: %.0f%%)\n",
							habits[i].CurrentStreak(), habits[i].CompletionRate(7))
					}
					found = true
					break
				}
			}
			if !found {
				fmt.Println("Привычка не найдена")
			}

		case "4":
			if len(habits) == 0 {
				fmt.Println("Нет привычек для удаления")
				continue
			}
			fmt.Println("Выбери привычку для удаления (введи ID):")
			for _, h := range habits {
				fmt.Printf("  [%d] %s\n", h.ID, h.Name)
			}
			fmt.Print("ID: ")
			scanner.Scan()
			var id int
			fmt.Sscan(scanner.Text(), &id)

			newHabits := []Habit{}
			deleted := false
			for _, h := range habits {
				if h.ID == id {
					deleted = true
					continue
				}
				newHabits = append(newHabits, h)
			}
			if !deleted {
				fmt.Println("Привычка не найдена")
				continue
			}
			habits = newHabits
			if err := saveHabits(filename, habits); err != nil {
				fmt.Println("Ошибка сохранения:", err)
			} else {
				fmt.Println("Привычка удалена")
			}

		case "5":
			if len(habits) == 0 {
				fmt.Println("Нет данных для статистики")
				continue
			}
			fmt.Print("За сколько последних дней показать статистику? ")
			scanner.Scan()
			var days int
			if _, err := fmt.Sscan(scanner.Text(), &days); err != nil || days <= 0 {
				fmt.Println("Введи положительное целое число")
				continue
			}

			fmt.Printf("\n=== Статистика за %d дн. ===\n", days)
			var totalRate float64
			for _, h := range habits {
				rate := h.CompletionRate(days)
				totalRate += rate
				fmt.Printf("  [%d] %s: %.1f%% (всего выполнено раз: %d)\n",
					h.ID, h.Name, rate, len(h.DoneAt))
			}
			fmt.Printf("Средний прогресс по всем привычкам: %.1f%%\n", totalRate/float64(len(habits)))

		case "0":
			fmt.Println("Пока! Не забывай про привычки 💪")
			return
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Println("Ошибка чтения ввода:", err)
	}

}
