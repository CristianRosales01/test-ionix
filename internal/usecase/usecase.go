package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"gov.cl/task-service/internal/core/domain"
	"gov.cl/task-service/internal/core/dto"
	"gov.cl/task-service/internal/ports"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUnauthorized      = errors.New("invalid credentials")
	ErrForbidden         = errors.New("operation not allowed")
	ErrExpiredTask       = errors.New("task is expired")
	ErrInvalidTransition = errors.New("invalid task status transition")
)

type Claims struct {
	UserID  uuid.UUID     `json:"uid"`
	Roles   []domain.Role `json:"roles"`
	Purpose string        `json:"purpose"`
	jwt.RegisteredClaims
}

type Usecase struct {
	users    ports.UserRepository
	sessions ports.SessionRepository
	tasks    ports.TaskRepository
	secret   []byte
	ttl      time.Duration
	now      func() time.Time
}

func New(
	users ports.UserRepository,
	sessions ports.SessionRepository,
	tasks ports.TaskRepository,
	secret string,
	ttl time.Duration,
) *Usecase {
	return &Usecase{users: users, sessions: sessions, tasks: tasks, secret: []byte(secret), ttl: ttl, now: time.Now}
}

func hasRole(roles []domain.Role, expected domain.Role) bool {
	for _, role := range roles {
		if role == expected {
			return true
		}
	}
	return false
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Usecase) issueToken(
	ctx context.Context,
	user domain.User,
	purpose string,
	ttl time.Duration,
) (string, time.Time, error) {
	now := s.now()
	expiresAt := now.Add(ttl)
	sessionID := uuid.New()

	claims := Claims{
		UserID:  user.ID,
		Roles:   user.Roles,
		Purpose: purpose,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        sessionID.String(),
			Subject:   user.ID.String(),
			Issuer:    "task-service",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	raw, err := token.SignedString(s.secret)
	if err != nil {
		return "", time.Time{}, err
	}

	if err := s.sessions.CreateSession(
		ctx,
		sessionID,
		user.ID,
		hashToken(raw),
		expiresAt,
	); err != nil {
		return "", time.Time{}, err
	}

	return raw, expiresAt, nil
}

func (s *Usecase) Login(ctx context.Context, request dto.LoginRequest) (dto.LoginResponse, error) {
	user, err := s.users.FindUserByUsername(ctx, strings.TrimSpace(request.Username))
	if err != nil {
		log.Printf("login: user lookup error=%v username=%s", err, request.Username)
		return dto.LoginResponse{}, ErrUnauthorized
	}
	log.Printf("login: found user=%s id=%s active=%v must_change_password=%v", user.Username, user.ID.String(), user.Active, user.MustChangePassword)
	if !user.Active {
		return dto.LoginResponse{}, ErrUnauthorized
	}

	hashLen := len(user.PasswordHash)
	prefix := ""
	if hashLen >= 4 {
		prefix = user.PasswordHash[:4]
	} else {
		prefix = user.PasswordHash
	}
	log.Printf("login attempt user=%s hash_prefix=%s hash_len=%d", user.Username, prefix, hashLen)

	if err := bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(request.Password),
	); err != nil {
		log.Printf("bcrypt compare failed for user=%s: %v", user.Username, err)
		return dto.LoginResponse{}, ErrUnauthorized
	}

	if user.MustChangePassword {
		token, _, err := s.issueToken(ctx, user, "password_change", 10*time.Minute)
		return dto.LoginResponse{
			MustChangePassword:  true,
			PasswordChangeToken: token,
		}, err
	}

	token, expiresAt, err := s.issueToken(ctx, user, "access", s.ttl)
	if err != nil {
		return dto.LoginResponse{}, err
	}
	return dto.LoginResponse{
		Token:            token,
		TokenType:        "Bearer",
		ExpiresInSeconds: int64(time.Until(expiresAt).Seconds()),
	}, nil
}

func validatePassword(password string) error {
	if len(password) < 12 {
		return errors.New("password must contain at least 12 characters")
	}

	var upper, lower, digit, special bool
	for _, char := range password {
		switch {
		case char >= 'A' && char <= 'Z':
			upper = true
		case char >= 'a' && char <= 'z':
			lower = true
		case char >= '0' && char <= '9':
			digit = true
		default:
			special = true
		}
	}

	if !upper || !lower || !digit || !special {
		return errors.New("password must include uppercase, lowercase, number, and symbol")
	}
	return nil
}

func (s *Usecase) ChangePassword(
	ctx context.Context,
	userID uuid.UUID,
	request dto.ChangePasswordRequest,
) error {
	if err := validatePassword(request.NewPassword); err != nil {
		return err
	}

	user, err := s.users.FindUserByID(ctx, userID)
	if err != nil {
		return err
	}

	if bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(request.CurrentPassword),
	) != nil {
		return ErrUnauthorized
	}

	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(request.NewPassword),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return err
	}

	return s.users.UpdateUserPassword(ctx, userID, string(passwordHash))
}

func (s *Usecase) CreateUser(
	ctx context.Context,
	actor Claims,
	request dto.CreateUserRequest,
) (domain.User, error) {
	if !hasRole(actor.Roles, domain.RoleAdministrator) {
		return domain.User{}, ErrForbidden
	}

	for _, role := range request.Roles {
		switch role {
		case domain.RoleAdministrator, domain.RoleExecutor, domain.RoleAuditor:
		default:
			return domain.User{}, fmt.Errorf("invalid role: %s", role)
		}
	}

	if err := validatePassword(request.TemporaryPassword); err != nil {
		return domain.User{}, err
	}

	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(request.TemporaryPassword),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return domain.User{}, err
	}

	return s.users.CreateUser(ctx, domain.User{
		Username:     strings.TrimSpace(request.Username),
		FullName:     strings.TrimSpace(request.FullName),
		PasswordHash: string(passwordHash),
	}, request.Roles)
}

func (s *Usecase) Logout(ctx context.Context, claims Claims) error {
	sessionID, err := uuid.Parse(claims.ID)
	if err != nil {
		return ErrUnauthorized
	}
	return s.sessions.RevokeSession(ctx, sessionID, claims.UserID, s.now())
}

func (s *Usecase) ValidateToken(
	ctx context.Context,
	raw string,
	expectedPurpose string,
) (Claims, error) {
	var claims Claims
	token, err := jwt.ParseWithClaims(
		raw,
		&claims,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, ErrUnauthorized
			}
			return s.secret, nil
		},
		jwt.WithIssuer("task-service"),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid || claims.Purpose != expectedPurpose {
		return Claims{}, ErrUnauthorized
	}

	sessionID, err := uuid.Parse(claims.ID)
	if err != nil {
		return Claims{}, ErrUnauthorized
	}

	active, err := s.sessions.IsSessionActive(
		ctx,
		sessionID,
		hashToken(raw),
		s.now(),
	)
	if err != nil || !active {
		return Claims{}, ErrUnauthorized
	}

	return claims, nil
}

func (s *Usecase) CreateTask(
	ctx context.Context,
	actor Claims,
	request dto.CreateTaskRequest,
) (domain.Task, error) {
	if !hasRole(actor.Roles, domain.RoleAdministrator) {
		return domain.Task{}, ErrForbidden
	}

	executorID, err := uuid.Parse(request.ExecutorID)
	if err != nil {
		return domain.Task{}, err
	}

	isExecutor, err := s.users.UserHasRole(ctx, executorID, domain.RoleExecutor)
	if err != nil || !isExecutor {
		return domain.Task{}, errors.New("assigned user is not an executor")
	}

	if !request.DueDate.After(s.now()) {
		return domain.Task{}, errors.New("due date must be in the future")
	}

	return s.tasks.CreateTask(ctx, domain.Task{
		Title:       strings.TrimSpace(request.Title),
		Description: strings.TrimSpace(request.Description),
		DueDate:     request.DueDate,
		CreatedBy:   actor.UserID,
	}, executorID, actor.UserID)
}

func (s *Usecase) ListTasks(ctx context.Context, actor Claims) ([]domain.Task, error) {
	if hasRole(actor.Roles, domain.RoleAdministrator) ||
		hasRole(actor.Roles, domain.RoleAuditor) {
		return s.tasks.ListAllTasks(ctx)
	}
	if hasRole(actor.Roles, domain.RoleExecutor) {
		return s.tasks.ListTasksByExecutor(ctx, actor.UserID)
	}
	return nil, ErrForbidden
}

func (s *Usecase) GetTask(
	ctx context.Context,
	actor Claims,
	taskID uuid.UUID,
) (domain.Task, error) {
	task, err := s.tasks.FindTaskByID(ctx, taskID)
	if err != nil {
		return domain.Task{}, err
	}

	if hasRole(actor.Roles, domain.RoleAdministrator) ||
		hasRole(actor.Roles, domain.RoleAuditor) ||
		task.AssignedTo == actor.UserID {
		return task, nil
	}
	return domain.Task{}, ErrForbidden
}

func (s *Usecase) UpdateTask(
	ctx context.Context,
	actor Claims,
	taskID uuid.UUID,
	request dto.UpdateTaskRequest,
) (domain.Task, error) {
	if !hasRole(actor.Roles, domain.RoleAdministrator) {
		return domain.Task{}, ErrForbidden
	}

	task, err := s.tasks.FindTaskByID(ctx, taskID)
	if err != nil {
		return domain.Task{}, err
	}

	task.Title = strings.TrimSpace(request.Title)
	task.Description = strings.TrimSpace(request.Description)
	task.DueDate = request.DueDate
	return s.tasks.UpdateTask(ctx, task)
}

func validTransition(from, to domain.TaskStatus) bool {
	switch from {
	case domain.TaskStatusAssigned:
		return to == domain.TaskStatusInProgress
	case domain.TaskStatusInProgress:
		return to == domain.TaskStatusOnHold ||
			to == domain.TaskStatusCompletedSuccess ||
			to == domain.TaskStatusCompletedError
	case domain.TaskStatusOnHold:
		return to == domain.TaskStatusInProgress ||
			to == domain.TaskStatusCompletedSuccess ||
			to == domain.TaskStatusCompletedError
	default:
		return false
	}
}

func (s *Usecase) UpdateTaskStatus(
	ctx context.Context,
	actor Claims,
	taskID uuid.UUID,
	request dto.UpdateTaskStatusRequest,
) error {
	task, err := s.tasks.FindTaskByID(ctx, taskID)
	if err != nil {
		return err
	}

	if task.IsExpired(s.now()) {
		return ErrExpiredTask
	}

	if !validTransition(task.Status, request.Status) {
		return ErrInvalidTransition
	}

	if !hasRole(actor.Roles, domain.RoleAdministrator) && task.AssignedTo != actor.UserID {
		return ErrForbidden
	}

	return s.tasks.UpdateTaskStatus(ctx, taskID, request.Status)
}

func (s *Usecase) DeleteTask(ctx context.Context, actor Claims, taskID uuid.UUID) error {
	if !hasRole(actor.Roles, domain.RoleAdministrator) {
		return ErrForbidden
	}
	return s.tasks.DeleteTask(ctx, taskID)
}

func (s *Usecase) AddTaskComment(ctx context.Context, actor Claims, taskID uuid.UUID, request dto.AddCommentRequest) (domain.Comment, error) {
	task, err := s.tasks.FindTaskByID(ctx, taskID)
	if err != nil {
		return domain.Comment{}, err
	}

	if !hasRole(actor.Roles, domain.RoleAdministrator) && !hasRole(actor.Roles, domain.RoleAuditor) && task.AssignedTo != actor.UserID {
		return domain.Comment{}, ErrForbidden
	}

	return s.tasks.AddTaskComment(ctx, domain.Comment{
		TaskID:  taskID,
		UserID:  actor.UserID,
		Comment: strings.TrimSpace(request.Comment),
	})
}

func (s *Usecase) ListTaskComments(ctx context.Context, actor Claims, taskID uuid.UUID) ([]domain.Comment, error) {
	task, err := s.tasks.FindTaskByID(ctx, taskID)
	if err != nil {
		return nil, err
	}

	if hasRole(actor.Roles, domain.RoleAdministrator) || hasRole(actor.Roles, domain.RoleAuditor) || task.AssignedTo == actor.UserID {
		return s.tasks.ListTaskComments(ctx, taskID)
	}
	return nil, ErrForbidden
}
