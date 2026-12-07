// Package report собирает статистику, пропуски и предупреждения переноса.
// В отчёт не попадают пароли, токены и строка подключения.
package report

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Stats struct {
	Read    int
	Written int
	Skipped int
}

type Report struct {
	StartedAt time.Time
	Title     string
	DryRun    bool
	Committed bool
	Partial   bool // импорт одной таблицы: печатать только её строку

	Departments    Stats
	SubDepartments Stats
	Positions      Stats
	Employees      Stats
	UsersRead      int

	Skips    []string
	Warnings []string
	Error    string
}

func New(dryRun bool) *Report {
	return &Report{StartedAt: time.Now(), DryRun: dryRun}
}

func (r *Report) Skip(format string, args ...any) {
	r.Skips = append(r.Skips, fmt.Sprintf(format, args...))
}

func (r *Report) Warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

func (r *Report) WriteTo(w io.Writer) (int64, error) {
	var b strings.Builder

	title := "Перенос данных в auth-service"
	if r.Title != "" {
		title += ": " + r.Title
	}
	fmt.Fprintf(&b, "%s, %s\n", title, r.StartedAt.Format("2006-01-02 15:04:05"))
	switch {
	case r.DryRun:
		b.WriteString("Режим: DRY_RUN — в БД ничего не записано\n")
	case r.Committed:
		b.WriteString("Режим: запись в БД — транзакция зафиксирована\n")
	default:
		b.WriteString("Режим: запись в БД — транзакция НЕ зафиксирована, база не изменена\n")
	}
	b.WriteString("\n")

	written := "записано"
	if r.DryRun {
		written = "будет записано"
	}
	line := func(name string, s Stats) {
		if r.Partial && s.Read == 0 {
			return
		}
		fmt.Fprintf(&b, "%-13s прочитано %-5s %s %-5s пропущено %d\n",
			name+":", fmt.Sprintf("%d,", s.Read), written, fmt.Sprintf("%d,", s.Written), s.Skipped)
	}
	line("Отделы", r.Departments)
	line("Подотделы", r.SubDepartments)
	line("Должности", r.Positions)
	line("Сотрудники", r.Employees)
	if !r.Partial || r.UsersRead > 0 {
		fmt.Fprintf(&b, "%-13s прочитано %d (только для ролей)\n", "Уч. записи:", r.UsersRead)
	}

	b.WriteString("\nПРОПУЩЕНО:\n")
	writeList(&b, r.Skips)
	b.WriteString("ПРЕДУПРЕЖДЕНИЯ:\n")
	writeList(&b, r.Warnings)

	if r.Error != "" {
		fmt.Fprintf(&b, "\nОШИБКА:\n  %s\n", r.Error)
	}

	n, err := io.WriteString(w, b.String())
	return int64(n), err
}

func writeList(b *strings.Builder, items []string) {
	if len(items) == 0 {
		b.WriteString("  нет\n")
		return
	}
	for _, s := range items {
		b.WriteString("  " + s + "\n")
	}
}

// Save печатает отчёт в консоль и сохраняет в файл.
func (r *Report) Save(path string) error {
	if _, err := r.WriteTo(os.Stdout); err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("создание папки для отчёта: %w", err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("создание файла отчёта: %w", err)
	}
	defer f.Close()
	if _, err := r.WriteTo(f); err != nil {
		return fmt.Errorf("запись файла отчёта: %w", err)
	}
	return f.Close()
}

// Append дописывает отчёт в конец файла (режим сервера: по отчёту на запрос).
func (r *Report) Append(path string) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("создание папки для отчёта: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("открытие файла отчёта: %w", err)
	}
	defer f.Close()
	if _, err := r.WriteTo(f); err != nil {
		return fmt.Errorf("запись файла отчёта: %w", err)
	}
	if _, err := io.WriteString(f, "\n"+strings.Repeat("-", 60)+"\n\n"); err != nil {
		return err
	}
	return f.Close()
}
