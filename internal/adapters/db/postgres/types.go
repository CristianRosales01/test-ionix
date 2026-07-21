package postgres

import (
	"time"

	"github.com/google/uuid"

	"gov.cl/task-service/internal/core/domain"
)

type userRow struct {
	ID                 uuid.UUID   `db:"id"`
	Username           string      `db:"username"`
	FullName           string      `db:"full_name"`
	PasswordHash       string      `db:"password_hash"`
	MustChangePassword bool        `db:"must_change_password"`
	Active             bool        `db:"active"`
	Role               domain.Role `db:"code"`
}

type taskRow struct {
	ID          uuid.UUID         `db:"id"`
	Title       string            `db:"title"`
	Description string            `db:"description"`
	DueDate     time.Time         `db:"due_date"`
	Status      domain.TaskStatus `db:"status"`
	AssignedTo  uuid.UUID         `db:"user_id"`
	CreatedBy   uuid.UUID         `db:"created_by"`
	CreatedAt   time.Time         `db:"created_at"`
	UpdatedAt   time.Time         `db:"updated_at"`
}

type createdUserRow struct {
	ID     uuid.UUID `db:"id"`
	Active bool      `db:"active"`
}

type createdTaskRow struct {
	ID        uuid.UUID         `db:"id"`
	Status    domain.TaskStatus `db:"status"`
	CreatedAt time.Time         `db:"created_at"`
	UpdatedAt time.Time         `db:"updated_at"`
}

type updatedAtRow struct {
	UpdatedAt time.Time `db:"updated_at"`
}

type commentRow struct {
	ID        uuid.UUID `db:"id"`
	TaskID    uuid.UUID `db:"task_id"`
	UserID    uuid.UUID `db:"user_id"`
	Comment   string    `db:"comment"`
	CreatedAt time.Time `db:"created_at"`
}

type createdCommentRow struct {
	ID        uuid.UUID `db:"id"`
	CreatedAt time.Time `db:"created_at"`
}
