package source

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

// Decode разбирает ответ, скопированный из Swagger: ответ эндпоинта целиком
// ({"pageNumber":..., "data":[...]}) или просто массив data.
// Если в ответе не все записи (страниц больше одной), возвращает ошибку.
func Decode[T any](raw []byte) ([]T, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")) // BOM от Блокнота
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, fmt.Errorf("пустые данные")
	}

	if raw[0] == '[' {
		var rows []T
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, fmt.Errorf("разбор JSON: %w", err)
		}
		return rows, nil
	}

	var p Page[T]
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("разбор JSON: %w", err)
	}
	if p.StatusCode != 0 && p.StatusCode != 200 {
		return nil, fmt.Errorf("statusCode = %d", p.StatusCode)
	}
	if p.TotalPages > 1 || len(p.Data) != p.TotalRecords {
		return nil, fmt.Errorf("в ответе %d записей из %d (страниц %d) — "+
			"выполните запрос в Swagger с PageNumber=1 и PageSize=1000 и вставьте ответ заново",
			len(p.Data), p.TotalRecords, p.TotalPages)
	}
	return p.Data, nil
}

// Имена файлов в SOURCE_DIR.
var sourceFiles = []string{"Department.json", "SubDepartment.json", "Position.json", "Employee.json", "User.json"}

// LoadFromDir читает данные из файлов вместо API.
func LoadFromDir(dir string, log *slog.Logger) (*Data, error) {
	var (
		d   Data
		err error
	)
	if d.Departments, err = readFile[Department](dir, sourceFiles[0], log); err != nil {
		return nil, err
	}
	if d.SubDepartments, err = readFile[SubDepartment](dir, sourceFiles[1], log); err != nil {
		return nil, err
	}
	if d.Positions, err = readFile[Position](dir, sourceFiles[2], log); err != nil {
		return nil, err
	}
	if d.Employees, err = readFile[Employee](dir, sourceFiles[3], log); err != nil {
		return nil, err
	}
	if d.Users, err = readFile[User](dir, sourceFiles[4], log); err != nil {
		return nil, err
	}
	return &d, nil
}

func readFile[T any](dir, name string, log *slog.Logger) ([]T, error) {
	path := filepath.Join(dir, name)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("чтение %s: %w", path, err)
	}
	rows, err := Decode[T](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	log.Info("прочитано", "файл", path, "записей", len(rows))
	return rows, nil
}
