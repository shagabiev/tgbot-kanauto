package models

import "time"

type Department string

const (
	DeptOP  Department = "OP"  // Отдел продаж
	DeptPSO Department = "PSO" // Постпродажное обслуживание
	DeptTO  Department = "TO"  // Транспортный отдел
)

type Position string

const (
	PosMOP  Position = "MOP"  // Менеджер ОП
	PosMPSO Position = "MPSO" // Менеджер ПСО
	PosTO   Position = "TO"   // Сотрудник ТО
	PosROП  Position = "ROP"  // Руководитель ОП
	PosRPSO Position = "RPSO" // Руководитель ПСО
	PosRTO  Position = "RTO"  // Руководитель ТО
)

type RequestStatus string

const (
	StatusCreated    RequestStatus = "created"
	StatusCanceled   RequestStatus = "canceled"
	StatusInProgress RequestStatus = "in_progress"
	StatusDone       RequestStatus = "done"
)

type User struct {
	ID           int64
	TelegramID   int64
	Username     string
	Department   Department
	Position     Position
	RegisteredAt time.Time
}

type Request struct {
	ID              int64
	AuthorID        int64
	AuthorDept      Department
	Text            string
	PhotoPath       *string
	Status          RequestStatus
	ExecutorID      *int64
	ResultPhotoPath *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type RequestDetail struct {
	ID               int64
	AuthorID         int64
	AuthorUsername   string
	AuthorPosition   Position
	AuthorDept       Department
	Text             string
	PhotoPath        *string
	Status           RequestStatus
	ExecutorID       *int64
	ExecutorUsername *string
	ExecutorPosition *Position
	ResultPhotoPath  *string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type UserRegistration struct {
	TelegramID int64
	Username   string
}

type RequestCreateParams struct {
	AuthorID   int64
	AuthorDept Department
	Text       string
	PhotoPath  *string
}
