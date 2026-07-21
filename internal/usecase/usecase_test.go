package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"gov.cl/task-service/internal/core/domain"
	"gov.cl/task-service/internal/core/dto"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// --- mocks ---
type mockUserRepo struct {
	findByUsername func(ctx context.Context, username string) (domain.User, error)
	findByID       func(ctx context.Context, id uuid.UUID) (domain.User, error)
	createUser     func(ctx context.Context, user domain.User, roles []domain.Role) (domain.User, error)
	updatePass     func(ctx context.Context, id uuid.UUID, hash string) error
	userHasRole    func(ctx context.Context, id uuid.UUID, role domain.Role) (bool, error)
}

func (m *mockUserRepo) FindUserByUsername(ctx context.Context, username string) (domain.User, error) {
	return m.findByUsername(ctx, username)
}
func (m *mockUserRepo) FindUserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return m.findByID(ctx, id)
}
func (m *mockUserRepo) CreateUser(ctx context.Context, user domain.User, roles []domain.Role) (domain.User, error) {
	return m.createUser(ctx, user, roles)
}
func (m *mockUserRepo) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	return m.updatePass(ctx, id, passwordHash)
}
func (m *mockUserRepo) UserHasRole(ctx context.Context, id uuid.UUID, role domain.Role) (bool, error) {
	return m.userHasRole(ctx, id, role)
}

type mockSessionRepo struct {
	createSession func(ctx context.Context, id, userID uuid.UUID, tokenHash string, expiresAt time.Time) error
	isActive      func(ctx context.Context, id uuid.UUID, tokenHash string, now time.Time) (bool, error)
	revoke        func(ctx context.Context, id, userID uuid.UUID, now time.Time) error
}

func (m *mockSessionRepo) CreateSession(ctx context.Context, id, userID uuid.UUID, tokenHash string, expiresAt time.Time) error {
	return m.createSession(ctx, id, userID, tokenHash, expiresAt)
}
func (m *mockSessionRepo) IsSessionActive(ctx context.Context, id uuid.UUID, tokenHash string, now time.Time) (bool, error) {
	return m.isActive(ctx, id, tokenHash, now)
}
func (m *mockSessionRepo) RevokeSession(ctx context.Context, id, userID uuid.UUID, now time.Time) error {
	return m.revoke(ctx, id, userID, now)
}

type mockTaskRepo struct {
	createTask       func(ctx context.Context, task domain.Task, executorID, assignedBy uuid.UUID) (domain.Task, error)
	findTaskByID     func(ctx context.Context, id uuid.UUID) (domain.Task, error)
	listAllTasks     func(ctx context.Context) ([]domain.Task, error)
	listByExecutor   func(ctx context.Context, userID uuid.UUID) ([]domain.Task, error)
	updateTask       func(ctx context.Context, task domain.Task) (domain.Task, error)
	updateTaskStatus func(ctx context.Context, id uuid.UUID, status domain.TaskStatus) error
	deleteTask       func(ctx context.Context, id uuid.UUID) error
	addComment       func(ctx context.Context, comment domain.Comment) (domain.Comment, error)
	listComments     func(ctx context.Context, taskID uuid.UUID) ([]domain.Comment, error)
}

func (m *mockTaskRepo) CreateTask(ctx context.Context, task domain.Task, executorID, assignedBy uuid.UUID) (domain.Task, error) {
	return m.createTask(ctx, task, executorID, assignedBy)
}
func (m *mockTaskRepo) FindTaskByID(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	return m.findTaskByID(ctx, id)
}
func (m *mockTaskRepo) ListAllTasks(ctx context.Context) ([]domain.Task, error) {
	return m.listAllTasks(ctx)
}
func (m *mockTaskRepo) ListTasksByExecutor(ctx context.Context, userID uuid.UUID) ([]domain.Task, error) {
	return m.listByExecutor(ctx, userID)
}
func (m *mockTaskRepo) UpdateTask(ctx context.Context, task domain.Task) (domain.Task, error) {
	return m.updateTask(ctx, task)
}
func (m *mockTaskRepo) UpdateTaskStatus(ctx context.Context, id uuid.UUID, status domain.TaskStatus) error {
	return m.updateTaskStatus(ctx, id, status)
}
func (m *mockTaskRepo) DeleteTask(ctx context.Context, id uuid.UUID) error {
	return m.deleteTask(ctx, id)
}
func (m *mockTaskRepo) AddTaskComment(ctx context.Context, comment domain.Comment) (domain.Comment, error) {
	return m.addComment(ctx, comment)
}
func (m *mockTaskRepo) ListTaskComments(ctx context.Context, taskID uuid.UUID) ([]domain.Comment, error) {
	return m.listComments(ctx, taskID)
}

// --- tests ---

func TestLogin_SuccessAndMustChange(t *testing.T) {
	password := "s3cr3tP@ssw0rd"
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

	user := domain.User{
		ID:           uuid.New(),
		Username:     "alice",
		PasswordHash: string(hash),
		Active:       true,
		Roles:        []domain.Role{domain.RoleExecutor},
	}

	urepo := &mockUserRepo{
		findByUsername: func(ctx context.Context, username string) (domain.User, error) {
			return user, nil
		},
	}
	srepo := &mockSessionRepo{
		createSession: func(ctx context.Context, id, userID uuid.UUID, tokenHash string, expiresAt time.Time) error {
			return nil
		},
	}
	trepo := &mockTaskRepo{}

	uc := New(urepo, srepo, trepo, "secret", time.Minute)

	// successful login
	resp, err := uc.Login(context.Background(), dto.LoginRequest{Username: "alice", Password: password})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Token == "" {
		t.Fatalf("expected token, got empty")
	}

	// must change password flow
	user.MustChangePassword = true
	urepo.findByUsername = func(ctx context.Context, username string) (domain.User, error) { return user, nil }
	resp2, err := uc.Login(context.Background(), dto.LoginRequest{Username: "alice", Password: password})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp2.MustChangePassword || resp2.PasswordChangeToken == "" {
		t.Fatalf("expected password change token, got %+v", resp2)
	}
}

func TestCreateTask_AuthorizationAndExecutorCheck(t *testing.T) {
	// actor without admin role
	actor := Claims{UserID: uuid.New(), Roles: []domain.Role{domain.RoleExecutor}}

	urepo := &mockUserRepo{}
	srepo := &mockSessionRepo{}
	trepo := &mockTaskRepo{}

	uc := New(urepo, srepo, trepo, "secret", time.Minute)

	_, err := uc.CreateTask(context.Background(), actor, dto.CreateTaskRequest{Title: "x", Description: "d", DueDate: time.Now().Add(time.Hour), ExecutorID: uuid.NewString()})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}

	// admin but executor check fails
	actor.Roles = []domain.Role{domain.RoleAdministrator}
	urepo.userHasRole = func(ctx context.Context, id uuid.UUID, role domain.Role) (bool, error) { return false, nil }
	_, err = uc.CreateTask(context.Background(), actor, dto.CreateTaskRequest{Title: "x", Description: "d", DueDate: time.Now().Add(time.Hour), ExecutorID: uuid.NewString()})
	if err == nil {
		t.Fatalf("expected error when assigned user is not executor")
	}
}

func TestUpdateTaskStatus_InvalidTransition(t *testing.T) {
	actor := Claims{UserID: uuid.New(), Roles: []domain.Role{domain.RoleAdministrator}}
	// task currently ASSIGNED
	taskID := uuid.New()
	tsk := domain.Task{ID: taskID, Status: domain.TaskStatusAssigned, AssignedTo: uuid.New(), DueDate: time.Now().Add(time.Hour)}

	trepo := &mockTaskRepo{
		findTaskByID: func(ctx context.Context, id uuid.UUID) (domain.Task, error) { return tsk, nil },
	}
	uc := New(&mockUserRepo{}, &mockSessionRepo{}, trepo, "secret", time.Minute)

	// try invalid transition ASSIGNED -> COMPLETED_SUCCESS
	err := uc.UpdateTaskStatus(context.Background(), actor, taskID, dto.UpdateTaskStatusRequest{Status: domain.TaskStatusCompletedSuccess})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected invalid transition error, got %v", err)
	}
}

func TestAddTaskComment_Authorized(t *testing.T) {
	userID := uuid.New()
	actor := Claims{UserID: userID, Roles: []domain.Role{domain.RoleExecutor}}
	taskID := uuid.New()
	tsk := domain.Task{ID: taskID, AssignedTo: userID}

	created := domain.Comment{ID: uuid.New(), TaskID: taskID, UserID: userID, Comment: "ok", CreatedAt: time.Now()}

	trepo := &mockTaskRepo{
		findTaskByID: func(ctx context.Context, id uuid.UUID) (domain.Task, error) { return tsk, nil },
		addComment:   func(ctx context.Context, comment domain.Comment) (domain.Comment, error) { return created, nil },
	}

	uc := New(&mockUserRepo{}, &mockSessionRepo{}, trepo, "secret", time.Minute)

	got, err := uc.AddTaskComment(context.Background(), actor, taskID, dto.AddCommentRequest{Comment: "ok"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != created.ID {
		t.Fatalf("expected created comment id %v got %v", created.ID, got.ID)
	}
}
