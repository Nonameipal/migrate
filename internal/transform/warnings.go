package transform

import (
	"strings"

	"migrate/internal/model"
	"migrate/internal/report"
	"migrate/internal/source"
)

// addWarnings: записи переносятся, но попадают в отчёт.
func addWarnings(emps []model.Employee, users []source.User, subDept map[int64]int64, rep *report.Report) {
	// 1. Совпадает логин AD — часть email до «@» без учёта регистра.
	logins := groupIDs(emps, func(e model.Employee) (string, bool) {
		login, _, _ := strings.Cut(e.Email, "@")
		return strings.ToLower(login), true
	})
	for _, login := range sortedKeys(logins) {
		if ids := logins[login]; len(ids) > 1 {
			rep.Warn("логин %q (часть email до @): сотрудники %s", login, joinIDs(ids))
		}
	}

	// 2. Отдел сотрудника не совпадает с отделом его подотдела.
	for _, e := range emps {
		if e.SubDepartmentID == nil {
			continue
		}
		if d := subDept[*e.SubDepartmentID]; d != e.DepartmentID {
			rep.Warn("employee %d: отдел %d, а подотдел %d относится к отделу %d",
				e.ID, e.DepartmentID, *e.SubDepartmentID, d)
		}
	}

	// 3. Сверка сотрудников с учётными записями /api/User.
	// Связь: User.employeeId == Employee.id или Employee.userId == User.id.
	usersByEmp := map[int64][]source.User{}
	usersByID := map[string]source.User{}
	for _, u := range users {
		if u.EmployeeID != nil {
			usersByEmp[*u.EmployeeID] = append(usersByEmp[*u.EmployeeID], u)
		}
		usersByID[strings.TrimSpace(u.ID)] = u
	}

	empByID := make(map[int64]model.Employee, len(emps))
	empByUserID := map[string]bool{}
	for _, e := range emps {
		empByID[e.ID] = e
		if e.UserID != nil {
			empByUserID[strings.TrimSpace(*e.UserID)] = true
		}

		byEmp := usersByEmp[e.ID]
		if e.UserID != nil {
			uid := strings.TrimSpace(*e.UserID)
			if _, ok := usersByID[uid]; !ok {
				rep.Warn("employee %d: userId %q есть, но учётной записи с таким id в /api/User нет", e.ID, uid)
			}
			for _, u := range byEmp {
				if strings.TrimSpace(u.ID) != uid {
					rep.Warn("employee %d: userId %q не совпадает с учётной записью %q (employeeId %d)",
						e.ID, uid, u.ID, e.ID)
				}
			}
		}
		if len(byEmp) > 1 {
			rep.Warn("employee %d: несколько учётных записей с employeeId %d", e.ID, e.ID)
		}
	}

	for _, u := range users {
		uid := strings.TrimSpace(u.ID)
		linkedByEmp := false
		if u.EmployeeID != nil {
			_, linkedByEmp = empByID[*u.EmployeeID]
		}
		if linkedByEmp || empByUserID[uid] {
			continue
		}
		if u.EmployeeID != nil {
			rep.Warn("user %s (%s): employeeId %d нет среди перенесённых сотрудников",
				u.ID, MapRole(u.Roles), *u.EmployeeID)
		} else {
			rep.Warn("user %s (%s): не связан ни с одним сотрудником — employeeId пустой и ни у кого нет такого userId",
				u.ID, MapRole(u.Roles))
		}
	}
}
