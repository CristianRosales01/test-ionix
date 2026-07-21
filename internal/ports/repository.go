package ports

import (
	"context"
	"errors"
	"time"

	"gov.cl/task-service/internal/core/domain"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("resource not found")
	ErrConflict = errors.New("data conflict")
)

type UserRepository interface {
	FindUserByUsername(ctx context.Context, username string) (domain.User, error)
	FindUserByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	CreateUser(ctx context.Context, user domain.User, roles []domain.Role) (domain.User, error)
	UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error
	UserHasRole(ctx context.Context, id uuid.UUID, role domain.Role) (bool, error)
}

type SessionRepository interface {
	CreateSession(ctx context.Context, id, userID uuid.UUID, tokenHash string, expiresAt time.Time) error
	IsSessionActive(ctx context.Context, id uuid.UUID, tokenHash string, now time.Time) (bool, error)
	RevokeSession(ctx context.Context, id, userID uuid.UUID, now time.Time) error
}

type TaskRepository interface {
	CreateTask(ctx context.Context, task domain.Task, executorID, assignedBy uuid.UUID) (domain.Task, error)
	FindTaskByID(ctx context.Context, id uuid.UUID) (domain.Task, error)
	ListAllTasks(ctx context.Context) ([]domain.Task, error)
	ListTasksByExecutor(ctx context.Context, userID uuid.UUID) ([]domain.Task, error)
	UpdateTask(ctx context.Context, task domain.Task) (domain.Task, error)
	UpdateTaskStatus(ctx context.Context, id uuid.UUID, status domain.TaskStatus) error
	DeleteTask(ctx context.Context, id uuid.UUID) error
	AddTaskComment(ctx context.Context, comment domain.Comment) (domain.Comment, error)
	ListTaskComments(ctx context.Context, taskID uuid.UUID) ([]domain.Comment, error)
}
