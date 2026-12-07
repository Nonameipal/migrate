package target

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"migrate/internal/model"
)

// LoadRefs читает из БД id существующих отделов, подотделов и должностей,
// чтобы проверять ссылки у записей, которые приходят по отдельности.
func LoadRefs(ctx context.Context, dsn string) (model.Refs, error) {
	refs := model.Refs{
		Departments:    map[int64]bool{},
		SubDepartments: map[int64]int64{},
		Positions:      map[int64]bool{},
	}

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return refs, fmt.Errorf("подключение к БД: %w", err)
	}
	defer conn.Close(context.Background())

	if err := scanIDs(ctx, conn, `SELECT id FROM departments`, refs.Departments); err != nil {
		return refs, fmt.Errorf("чтение departments: %w", err)
	}
	if err := scanIDs(ctx, conn, `SELECT id FROM positions`, refs.Positions); err != nil {
		return refs, fmt.Errorf("чтение positions: %w", err)
	}

	rows, err := conn.Query(ctx, `SELECT id, department_id FROM sub_departments`)
	if err != nil {
		return refs, fmt.Errorf("чтение sub_departments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, deptID int64
		if err := rows.Scan(&id, &deptID); err != nil {
			return refs, fmt.Errorf("чтение sub_departments: %w", err)
		}
		refs.SubDepartments[id] = deptID
	}
	if err := rows.Err(); err != nil {
		return refs, fmt.Errorf("чтение sub_departments: %w", err)
	}
	return refs, nil
}

func scanIDs(ctx context.Context, conn *pgx.Conn, q string, out map[int64]bool) error {
	rows, err := conn.Query(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		out[id] = true
	}
	return rows.Err()
}
