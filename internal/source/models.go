// Package source читает данные из API исходной системы (C#).
package source

// Page — общий формат ответа всех списочных эндпоинтов.
type Page[T any] struct {
	PageNumber   int `json:"pageNumber"`
	PageSize     int `json:"pageSize"`
	TotalPages   int `json:"totalPages"`
	TotalRecords int `json:"totalRecords"`
	StatusCode   int `json:"statusCode"`
	Data         []T `json:"data"`
}

// Вложенные списки employees и announcements намеренно не описаны:
// encoding/json их пропускает.

type Department struct {
	ID   int64   `json:"id"`
	Name *string `json:"name"`
}

type SubDepartment struct {
	ID           int64   `json:"id"`
	Name         *string `json:"name"`
	DepartmentID *int64  `json:"departmentId"`
}

type Position struct {
	ID    int64   `json:"id"`
	Title *string `json:"title"`
}

type Employee struct {
	ID              int64   `json:"id"`
	FirstName       *string `json:"firstName"`
	LastName        *string `json:"lastName"`
	Email           *string `json:"email"`
	Phone           *string `json:"phone"`
	Address         *string `json:"address"`
	PositionID      *int64  `json:"positionId"`
	DepartmentID    *int64  `json:"departmentId"`
	SubDepartmentID *int64  `json:"subDepartmentId"`
	UserID          *string `json:"userId"`
}

// User — учётная запись. Берём только id, roles и employeeId.
type User struct {
	ID         string   `json:"id"`
	Roles      []string `json:"roles"`
	EmployeeID *int64   `json:"employeeId"`
}

// Data — всё, что прочитано из API.
type Data struct {
	Departments    []Department
	SubDepartments []SubDepartment
	Positions      []Position
	Employees      []Employee
	Users          []User
}
