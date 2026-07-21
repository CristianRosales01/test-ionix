package dto

import (
	"time"

	"gov.cl/task-service/internal/core/domain"
)

type LoginRequest struct {
	Username string `json:"username" binding:"required,min=3,max=80"`
	Password string `json:"password" binding:"required,min=8,max=128"`
}

type LoginResponse struct {
	Token               string `json:"token,omitempty"`
	TokenType           string `json:"token_type,omitempty"`
	ExpiresInSeconds    int64  `json:"expires_in_seconds,omitempty"`
	MustChangePassword  bool   `json:"must_change_password"`
	PasswordChangeToken string `json:"password_change_token,omitempty"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required,min=8,max=128"`
	NewPassword     string `json:"new_password" binding:"required,min=12,max=128"`
}

type CreateUserRequest struct {
	Username          string        `json:"username" binding:"required,min=3,max=80"`
	FullName          string        `json:"full_name" binding:"required,min=2,max=160"`
	TemporaryPassword string        `json:"temporary_password" binding:"required,min=12,max=128"`
	Roles             []domain.Role `json:"roles" binding:"required,min=1"`
}

type CreateTaskRequest struct {
	Title       string    `json:"title" binding:"required,min=1,max=200"`
	Description string    `json:"description" binding:"required,min=1,max=5000"`
	DueDate     time.Time `json:"due_date" binding:"required"`
	ExecutorID  string    `json:"executor_id" binding:"required,uuid"`
}

type UpdateTaskRequest struct {
	Title       string    `json:"title" binding:"required,min=1,max=200"`
	Description string    `json:"description" binding:"required,min=1,max=5000"`
	DueDate     time.Time `json:"due_date" binding:"required"`
}

type UpdateTaskStatusRequest struct {
	Status domain.TaskStatus `json:"status" binding:"required"`
}

type AddCommentRequest struct {
	Comment string `json:"comment" binding:"required,min=1,max=4000"`
}
