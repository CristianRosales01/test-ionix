package domain

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleAdministrator Role = "ADMINISTRATOR"
	RoleExecutor      Role = "EXECUTOR"
	RoleAuditor       Role = "AUDITOR"
)

type TaskStatus string

const (
	TaskStatusAssigned         TaskStatus = "ASSIGNED"
	TaskStatusInProgress       TaskStatus = "IN_PROGRESS"
	TaskStatusOnHold           TaskStatus = "ON_HOLD"
	TaskStatusCompletedSuccess TaskStatus = "COMPLETED_SUCCESS"
	TaskStatusCompletedError   TaskStatus = "COMPLETED_ERROR"
)

type User struct {
	ID                 uuid.UUID
	Username           string
	FullName           string
	PasswordHash       string
	MustChangePassword bool
	Active             bool
	Roles              []Role
}

type Task struct {
	ID          uuid.UUID  `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	DueDate     time.Time  `json:"due_date"`
	Status      TaskStatus `json:"status"`
	AssignedTo  uuid.UUID  `json:"assigned_to"`
	CreatedBy   uuid.UUID  `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (t Task) IsExpired(now time.Time) bool {
	return now.After(t.DueDate)
}

type Comment struct {
	ID        uuid.UUID `json:"id"`
	TaskID    uuid.UUID `json:"task_id"`
	UserID    uuid.UUID `json:"user_id"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}
