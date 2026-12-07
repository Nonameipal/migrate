// Package model — очищенные записи, готовые к записи в таблицы auth-service.
package model

type Department struct {
	ID   int64
	Name string
}

type SubDepartment struct {
	ID           int64
	Name         string
	DepartmentID int64
}

type Position struct {
	ID    int64
	Title string
}

type Employee struct {
	ID              int64
	UserID          *string
	FirstName       string
	LastName        string
	Email           string
	Phone           *string
	Address         *string
	DepartmentID    int64
	SubDepartmentID *int64
	PositionID      int64
	Role            string
}

// Batch — всё, что прошло проверку и будет записано.
type Batch struct {
	Departments    []Department
	SubDepartments []SubDepartment
	Positions      []Position
	Employees      []Employee
}

// Refs — существующие отделы, подотделы и должности, на которые можно ссылаться.
type Refs struct {
	Departments    map[int64]bool
	SubDepartments map[int64]int64 // id подотдела → id его отдела
	Positions      map[int64]bool
}
