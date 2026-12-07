// Package transform очищает и проверяет данные источника по правилам ТЗ.
package transform

import (
	"fmt"
	"slices"
	"strings"

	"migrate/internal/model"
	"migrate/internal/report"
	"migrate/internal/source"
)

// Run проверяет все таблицы сразу (режим чтения из API или файлов).
// Ссылки проверяются только по прошедшим проверку записям:
// подотдел с пропущенным отделом тоже пропускается.
func Run(src *source.Data, rep *report.Report) *model.Batch {
	var b model.Batch

	b.Departments = Departments(src.Departments, rep)
	refs := model.Refs{
		Departments:    map[int64]bool{},
		SubDepartments: map[int64]int64{},
		Positions:      map[int64]bool{},
	}
	for _, d := range b.Departments {
		refs.Departments[d.ID] = true
	}

	b.SubDepartments = SubDepartments(src.SubDepartments, refs.Departments, rep)
	for _, s := range b.SubDepartments {
		refs.SubDepartments[s.ID] = s.DepartmentID
	}

	b.Positions = Positions(src.Positions, rep)
	for _, p := range b.Positions {
		refs.Positions[p.ID] = true
	}

	b.Employees = Employees(src.Employees, src.Users, refs, rep)
	return &b
}

func Departments(src []source.Department, rep *report.Report) []model.Department {
	var out []model.Department
	seen := map[int64]bool{}
	rep.Departments.Read = len(src)

	for _, d := range src {
		var is issues
		if seen[d.ID] {
			is.add("повторный id")
		}
		seen[d.ID] = true
		name := required(&is, "name", d.Name, maxName)
		if len(is) > 0 {
			rep.Skip("department %d: %s", d.ID, is)
			rep.Departments.Skipped++
			continue
		}
		out = append(out, model.Department{ID: d.ID, Name: name})
	}
	rep.Departments.Written = len(out)
	return out
}

func SubDepartments(src []source.SubDepartment, depts map[int64]bool, rep *report.Report) []model.SubDepartment {
	var out []model.SubDepartment
	seen := map[int64]bool{}
	rep.SubDepartments.Read = len(src)

	for _, s := range src {
		var is issues
		if seen[s.ID] {
			is.add("повторный id")
		}
		seen[s.ID] = true
		name := required(&is, "name", s.Name, maxName)
		var deptID int64
		switch {
		case s.DepartmentID == nil:
			is.add("пустой departmentId")
		case !depts[*s.DepartmentID]:
			is.add("department_id %d не найден", *s.DepartmentID)
		default:
			deptID = *s.DepartmentID
		}
		if len(is) > 0 {
			rep.Skip("sub_department %d: %s", s.ID, is)
			rep.SubDepartments.Skipped++
			continue
		}
		out = append(out, model.SubDepartment{ID: s.ID, Name: name, DepartmentID: deptID})
	}
	rep.SubDepartments.Written = len(out)
	return out
}

func Positions(src []source.Position, rep *report.Report) []model.Position {
	var out []model.Position
	seen := map[int64]bool{}
	rep.Positions.Read = len(src)

	for _, p := range src {
		var is issues
		if seen[p.ID] {
			is.add("повторный id")
		}
		seen[p.ID] = true
		title := required(&is, "title", p.Title, maxTitle)
		if len(is) > 0 {
			rep.Skip("position %d: %s", p.ID, is)
			rep.Positions.Skipped++
			continue
		}
		out = append(out, model.Position{ID: p.ID, Title: title})
	}
	rep.Positions.Written = len(out)
	return out
}

// Employees проверяет сотрудников. Роли берутся из users (/api/User).
func Employees(src []source.Employee, users []source.User, refs model.Refs, rep *report.Report) []model.Employee {
	rep.Employees.Read = len(src)
	rep.UsersRead = len(users)

	roles := newRoleIndex(users)
	seen := map[int64]bool{}
	var candidates []model.Employee

	for _, e := range src {
		var is issues
		if seen[e.ID] {
			is.add("повторный id")
		}
		seen[e.ID] = true

		emp := model.Employee{
			ID:        e.ID,
			UserID:    asIs(&is, "userId", e.UserID, maxUserID),
			FirstName: required(&is, "firstName", e.FirstName, maxName),
			LastName:  required(&is, "lastName", e.LastName, maxName),
			Email:     required(&is, "email", e.Email, maxEmail),
			Phone:     optional(&is, "phone", e.Phone, maxPhone),
			Address:   optional(&is, "address", e.Address, maxAddress),
		}
		emp.Role = roles.role(emp.ID, emp.UserID)

		switch {
		case e.DepartmentID == nil:
			is.add("пустой departmentId")
		case !refs.Departments[*e.DepartmentID]:
			is.add("department_id %d не найден", *e.DepartmentID)
		default:
			emp.DepartmentID = *e.DepartmentID
		}

		switch {
		case e.PositionID == nil:
			is.add("пустой positionId")
		case !refs.Positions[*e.PositionID]:
			is.add("position_id %d не найден", *e.PositionID)
		default:
			emp.PositionID = *e.PositionID
		}

		if e.SubDepartmentID != nil {
			if _, ok := refs.SubDepartments[*e.SubDepartmentID]; !ok {
				is.add("sub_department_id %d не найден", *e.SubDepartmentID)
			} else {
				id := *e.SubDepartmentID
				emp.SubDepartmentID = &id
			}
		}

		if len(is) > 0 {
			rep.Skip("employee %d: %s", e.ID, is)
			rep.Employees.Skipped++
			continue
		}
		candidates = append(candidates, emp)
	}

	// user_id уникален в auth-service: дубль уронил бы всю транзакцию,
	// поэтому все сотрудники с одинаковым userId пропускаются.
	dupUser := groupIDs(candidates, func(e model.Employee) (string, bool) {
		if e.UserID == nil {
			return "", false
		}
		return *e.UserID, true
	})
	var out []model.Employee
	for _, e := range candidates {
		if e.UserID != nil && len(dupUser[*e.UserID]) > 1 {
			rep.Skip("employee %d: user_id %q повторяется у сотрудников %s",
				e.ID, *e.UserID, joinIDs(dupUser[*e.UserID]))
			rep.Employees.Skipped++
			continue
		}
		out = append(out, e)
	}

	addWarnings(out, users, refs.SubDepartments, rep)
	rep.Employees.Written = len(out)
	return out
}

// groupIDs группирует id сотрудников по ключу, сохраняя порядок.
func groupIDs(emps []model.Employee, key func(model.Employee) (string, bool)) map[string][]int64 {
	out := map[string][]int64{}
	for _, e := range emps {
		if k, ok := key(e); ok {
			out[k] = append(out[k], e.ID)
		}
	}
	return out
}

func joinIDs(ids []int64) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = fmt.Sprint(id)
	}
	return strings.Join(s, ", ")
}

func sortedKeys(m map[string][]int64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
