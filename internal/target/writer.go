// Package target пишет данные в PostgreSQL auth-service одной транзакцией.
package target

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"migrate/internal/model"
)

const (
	upsertDepartment = `
INSERT INTO departments (id, name, created_at, updated_at)
VALUES ($1, $2, now(), now())
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, updated_at = now()`

	upsertSubDepartment = `
INSERT INTO sub_departments (id, name, department_id, created_at, updated_at)
VALUES ($1, $2, $3, now(), now())
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name,
    department_id = EXCLUDED.department_id, updated_at = now()`

	upsertPosition = `
INSERT INTO positions (id, title, created_at, updated_at)
VALUES ($1, $2, now(), now())
ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, updated_at = now()`

	// role и is_active задаются только при вставке: при повторном запуске
	// роли, назначенные в auth-service, не затираются.
	upsertEmployee = `
INSERT INTO employees (id, user_id, first_name, last_name, email, phone, address,
    department_id, sub_department_id, position_id, role, is_active, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, true, now(), now())
ON CONFLICT (id) DO UPDATE SET user_id = EXCLUDED.user_id,
    first_name = EXCLUDED.first_name, last_name = EXCLUDED.last_name,
    email = EXCLUDED.email, phone = EXCLUDED.phone, address = EXCLUDED.address,
    department_id = EXCLUDED.department_id,
    sub_department_id = EXCLUDED.sub_department_id,
    position_id = EXCLUDED.position_id, updated_at = now()`
)

// Таблицы в порядке записи: иначе внешние ключи не дадут вставить запись.
var tables = []string{"departments", "sub_departments", "positions", "employees"}

// Write записывает всё одной транзакцией. При любой ошибке откатывается всё,
// и база остаётся как до запуска.
func Write(ctx context.Context, dsn string, b *model.Batch) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		// Текст ошибки pgx не содержит пароль; сам DSN не выводим.
		return fmt.Errorf("подключение к БД: %w", err)
	}
	defer conn.Close(context.Background())

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("открытие транзакции: %w", err)
	}
	defer tx.Rollback(context.Background()) // после Commit ничего не делает

	for _, d := range b.Departments {
		if _, err := tx.Exec(ctx, upsertDepartment, d.ID, d.Name); err != nil {
			return fmt.Errorf("department %d: %w", d.ID, err)
		}
	}
	for _, s := range b.SubDepartments {
		if _, err := tx.Exec(ctx, upsertSubDepartment, s.ID, s.Name, s.DepartmentID); err != nil {
			return fmt.Errorf("sub_department %d: %w", s.ID, err)
		}
	}
	for _, p := range b.Positions {
		if _, err := tx.Exec(ctx, upsertPosition, p.ID, p.Title); err != nil {
			return fmt.Errorf("position %d: %w", p.ID, err)
		}
	}
	for _, e := range b.Employees {
		if _, err := tx.Exec(ctx, upsertEmployee,
			e.ID, e.UserID, e.FirstName, e.LastName, e.Email, e.Phone, e.Address,
			e.DepartmentID, e.SubDepartmentID, e.PositionID, e.Role,
		); err != nil {
			return fmt.Errorf("employee %d: %w", e.ID, err)
		}
	}

	// Сдвигаем счётчики id, чтобы новые записи auth-service не получили
	// занятый id. Имя счётчика берём у самой таблицы (departments_id_seq и т.д.).
	for _, t := range tables {
		q := fmt.Sprintf(
			`SELECT setval(pg_get_serial_sequence('%s', 'id'), (SELECT COALESCE(MAX(id), 1) FROM %s))`,
			t, t)
		if _, err := tx.Exec(ctx, q); err != nil {
			return fmt.Errorf("сдвиг счётчика id для %s: %w", t, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("фиксация транзакции: %w", err)
	}
	return nil
}
