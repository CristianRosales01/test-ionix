package postgres

import (
	"time"

	"github.com/google/uuid"

	"gov.cl/task-service/internal/core/domain"
)

// userWithRole is a DTO to scan user rows joined with role code
type userWithRole struct {
	ID                 uuid.UUID   `gorm:"column:id"`
	Username           string      `gorm:"column:username"`
	FullName           string      `gorm:"column:full_name"`
	PasswordHash       string      `gorm:"column:password_hash"`
	MustChangePassword bool        `gorm:"column:must_change_password"`
	Active             bool        `gorm:"column:active"`
	Role               domain.Role `gorm:"column:code"`
}

// taskWithAssigned is used to scan joined task + assigned user results
type taskWithAssigned struct {
	ID          uuid.UUID         `gorm:"column:id"`
	Title       string            `gorm:"column:title"`
	Description string            `gorm:"column:description"`
	DueDate     time.Time         `gorm:"column:due_date"`
	Status      domain.TaskStatus `gorm:"column:status"`
	AssignedTo  uuid.UUID         `gorm:"column:user_id"`
	CreatedBy   uuid.UUID         `gorm:"column:created_by"`
	CreatedAt   time.Time         `gorm:"column:created_at"`
	UpdatedAt   time.Time         `gorm:"column:updated_at"`
}

// GORM models for use by the Postgres adapter
type userModel struct {
	ID                 uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey;column:id"`
	Username           string    `gorm:"column:username"`
	FullName           string    `gorm:"column:full_name"`
	PasswordHash       string    `gorm:"column:password_hash"`
	MustChangePassword bool      `gorm:"column:must_change_password"`
	Active             bool      `gorm:"column:active"`
	CreatedAt          time.Time `gorm:"column:created_at"`
	UpdatedAt          time.Time `gorm:"column:updated_at"`
}

type roleModel struct {
	ID   uuid.UUID `gorm:"type:uuid;column:id"`
	Code string    `gorm:"column:code"`
}

type userRoleModel struct {
	UserID uuid.UUID `gorm:"type:uuid;column:user_id"`
	RoleID uuid.UUID `gorm:"type:uuid;column:role_id"`
}

type taskModel struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey;column:id"`
	Title       string    `gorm:"column:title"`
	Description string    `gorm:"column:description"`
	DueDate     time.Time `gorm:"column:due_date"`
	Status      string    `gorm:"column:status"`
	CreatedBy   uuid.UUID `gorm:"type:uuid;column:created_by"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

type userTaskModel struct {
	UserID     uuid.UUID `gorm:"type:uuid;column:user_id"`
	TaskID     uuid.UUID `gorm:"type:uuid;column:task_id"`
	AssignedBy uuid.UUID `gorm:"type:uuid;column:assigned_by"`
}

type sessionModel struct {
	ID        uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey;column:id"`
	UserID    uuid.UUID  `gorm:"type:uuid;column:user_id"`
	TokenHash string     `gorm:"column:token_hash"`
	ExpiresAt time.Time  `gorm:"column:expires_at"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
}

type taskCommentModel struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey;column:id"`
	TaskID    uuid.UUID `gorm:"type:uuid;column:task_id"`
	UserID    uuid.UUID `gorm:"type:uuid;column:user_id"`
	Comment   string    `gorm:"column:comment"`
	CreatedAt time.Time `gorm:"column:created_at"`
}
