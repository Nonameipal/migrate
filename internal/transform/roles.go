package transform

import (
	"strings"

	"migrate/internal/source"
)

// Роли auth-service (колонка employees.role).
const (
	RoleBasic      = "basic"
	RoleSuperAdmin = "super_admin"
)

// MapRole переводит роли исходной системы в роль auth-service.
// Роли в источнике накопительные (["Basic", "Admin", "SuperAdmin"]), поэтому
// достаточно наличия SuperAdmin. В auth-service есть только basic и super_admin,
// поэтому Admin получает basic. Чтобы поменять правило, правьте эту функцию.
func MapRole(roles []string) string {
	for _, r := range roles {
		if strings.EqualFold(strings.TrimSpace(r), "SuperAdmin") {
			return RoleSuperAdmin
		}
	}
	return RoleBasic
}

// roleIndex находит роль сотрудника двумя способами:
// по User.employeeId == Employee.id и по Employee.userId == User.id
// (у части учётных записей employeeId = null, связь только через userId).
type roleIndex struct {
	byEmployee map[int64]string
	byUserID   map[string]string
}

func newRoleIndex(users []source.User) roleIndex {
	idx := roleIndex{byEmployee: map[int64]string{}, byUserID: map[string]string{}}
	for _, u := range users {
		role := MapRole(u.Roles)
		if u.EmployeeID != nil {
			idx.byEmployee[*u.EmployeeID] = maxRole(idx.byEmployee[*u.EmployeeID], role)
		}
		if id := strings.TrimSpace(u.ID); id != "" {
			idx.byUserID[id] = maxRole(idx.byUserID[id], role)
		}
	}
	return idx
}

// role: если найдено несколько учётных записей, побеждает super_admin.
func (idx roleIndex) role(employeeID int64, userID *string) string {
	role := RoleBasic
	if r, ok := idx.byEmployee[employeeID]; ok {
		role = maxRole(role, r)
	}
	if userID != nil {
		if r, ok := idx.byUserID[strings.TrimSpace(*userID)]; ok {
			role = maxRole(role, r)
		}
	}
	return role
}

// maxRole: super_admin старше basic. "" (нет роли) младше обеих.
func maxRole(a, b string) string {
	if a == RoleSuperAdmin || b == RoleSuperAdmin {
		return RoleSuperAdmin
	}
	if a == "" {
		return b
	}
	return a
}
