package postgres

import (
	"context"
	"errors"
	"time"

	"gov.cl/task-service/internal/core/domain"
	"gov.cl/task-service/internal/ports"

	"github.com/georgysavva/scany/pgxscan"
	"github.com/google/uuid"
	"github.com/jackc/pgconn"
	"github.com/jackc/pgx/v4"
	"github.com/jackc/pgx/v4/pgxpool"
)

type PostgresRepository struct {
	db *pgxpool.Pool
}

func NewPostgresRepository(db *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func mapPostgresError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ports.ErrConflict
	}
	return err
}

const userSelect = `
SELECT u.id, u.username, u.full_name, u.password_hash,
       u.must_change_password, u.active, r.code
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
JOIN roles r ON r.id = ur.role_id`

func (r *PostgresRepository) scanUser(ctx context.Context, query string, args ...any) (domain.User, error) {
	var rows []userRow

	if err := pgxscan.Select(ctx, r.db, &rows, query, args...); err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	if len(rows) == 0 {
		return domain.User{}, ports.ErrNotFound
	}

	user := domain.User{
		ID:                 rows[0].ID,
		Username:           rows[0].Username,
		FullName:           rows[0].FullName,
		PasswordHash:       rows[0].PasswordHash,
		MustChangePassword: rows[0].MustChangePassword,
		Active:             rows[0].Active,
		Roles:              make([]domain.Role, 0, len(rows)),
	}
	for _, rrow := range rows {
		user.Roles = append(user.Roles, rrow.Role)
	}
	return user, nil
}

func (r *PostgresRepository) FindUserByUsername(ctx context.Context, username string) (domain.User, error) {
	return r.scanUser(ctx, userSelect+" WHERE lower(u.username) = lower($1)", username)
}

func (r *PostgresRepository) FindUserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return r.scanUser(ctx, userSelect+" WHERE u.id = $1", id)
}

func (r *PostgresRepository) CreateUser(ctx context.Context, user domain.User, roles []domain.Role) (domain.User, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.User{}, err
	}
	defer tx.Rollback(ctx)

	var created createdUserRow
	if err := pgxscan.Get(ctx, tx, &created, `
        INSERT INTO users(username, full_name, password_hash, must_change_password)
        VALUES($1, $2, $3, TRUE)
        RETURNING id, active`,
		user.Username,
		user.FullName,
		user.PasswordHash,
	); err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	user.ID = created.ID
	user.Active = created.Active

	for _, role := range roles {
		tag, err := tx.Exec(ctx, `
            INSERT INTO user_roles(user_id, role_id)
            SELECT $1, id FROM roles WHERE code = $2`,
			user.ID,
			role,
		)
		if err != nil {
			return domain.User{}, mapPostgresError(err)
		}
		if tag.RowsAffected() != 1 {
			return domain.User{}, ports.ErrNotFound
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, err
	}

	user.Roles = roles
	user.MustChangePassword = true
	return user, nil
}

func (r *PostgresRepository) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	tag, err := r.db.Exec(ctx, `
        UPDATE users
        SET password_hash = $2,
            must_change_password = FALSE,
            updated_at = now()
        WHERE id = $1 AND active`,
		id,
		passwordHash,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) UserHasRole(ctx context.Context, id uuid.UUID, role domain.Role) (bool, error) {
	var exists bool
	if err := pgxscan.Get(ctx, r.db, &exists, `
        SELECT EXISTS(
            SELECT 1
            FROM user_roles ur
            JOIN roles r ON r.id = ur.role_id
            WHERE ur.user_id = $1 AND r.code = $2
        )`, id, role); err != nil {
		return false, err
	}
	return exists, nil
}

func (r *PostgresRepository) CreateSession(
	ctx context.Context,
	id, userID uuid.UUID,
	tokenHash string,
	expiresAt time.Time,
) error {
	_, err := r.db.Exec(ctx, `
        INSERT INTO sessions(id, user_id, token_hash, expires_at)
        VALUES($1, $2, $3, $4)`,
		id,
		userID,
		tokenHash,
		expiresAt,
	)
	return err
}

func (r *PostgresRepository) IsSessionActive(
	ctx context.Context,
	id uuid.UUID,
	tokenHash string,
	now time.Time,
) (bool, error) {
	var exists bool
	if err := pgxscan.Get(ctx, r.db, &exists, `
        SELECT EXISTS(
            SELECT 1
            FROM sessions
            WHERE id = $1
              AND token_hash = $2
              AND revoked_at IS NULL
              AND expires_at > $3
        )`, id, tokenHash, now); err != nil {
		return false, err
	}
	return exists, nil
}

func (r *PostgresRepository) RevokeSession(
	ctx context.Context,
	id, userID uuid.UUID,
	now time.Time,
) error {
	tag, err := r.db.Exec(ctx, `
        UPDATE sessions
        SET revoked_at = $3
        WHERE id = $1
          AND user_id = $2
          AND revoked_at IS NULL`,
		id,
		userID,
		now,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrNotFound
	}
	return nil
}

const taskSelect = `
SELECT t.id, t.title, t.description, t.due_date, t.status,
       ut.user_id, t.created_by, t.created_at, t.updated_at
FROM tasks t
JOIN user_tasks ut ON ut.task_id = t.id`

func (r *PostgresRepository) CreateTask(
	ctx context.Context,
	task domain.Task,
	executorID, assignedBy uuid.UUID,
) (domain.Task, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	defer tx.Rollback(ctx)

	var createdTask createdTaskRow
	if err := pgxscan.Get(ctx, tx, &createdTask, `
        INSERT INTO tasks(title, description, due_date, created_by)
        VALUES($1, $2, $3, $4)
        RETURNING id, status, created_at, updated_at`,
		task.Title,
		task.Description,
		task.DueDate,
		task.CreatedBy,
	); err != nil {
		return domain.Task{}, mapPostgresError(err)
	}
	task.ID = createdTask.ID
	task.Status = createdTask.Status
	task.CreatedAt = createdTask.CreatedAt
	task.UpdatedAt = createdTask.UpdatedAt

	_, err = tx.Exec(ctx, `
        INSERT INTO user_tasks(user_id, task_id, assigned_by)
        VALUES($1, $2, $3)`,
		executorID,
		task.ID,
		assignedBy,
	)
	if err != nil {
		return domain.Task{}, mapPostgresError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Task{}, err
	}

	task.AssignedTo = executorID
	return task, nil
}

func (r *PostgresRepository) FindTaskByID(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	var row taskRow

	if err := pgxscan.Get(ctx, r.db, &row, taskSelect+" WHERE t.id = $1", id); err != nil {
		return domain.Task{}, mapPostgresError(err)
	}

	task := domain.Task{
		ID:          row.ID,
		Title:       row.Title,
		Description: row.Description,
		DueDate:     row.DueDate,
		Status:      row.Status,
		AssignedTo:  row.AssignedTo,
		CreatedBy:   row.CreatedBy,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	return task, nil
}

func (r *PostgresRepository) listTasks(ctx context.Context, query string, args ...any) ([]domain.Task, error) {
	var rows []taskRow

	if err := pgxscan.Select(ctx, r.db, &rows, query, args...); err != nil {
		return nil, err
	}

	tasks := make([]domain.Task, 0, len(rows))
	for _, rrow := range rows {
		tasks = append(tasks, domain.Task{
			ID:          rrow.ID,
			Title:       rrow.Title,
			Description: rrow.Description,
			DueDate:     rrow.DueDate,
			Status:      rrow.Status,
			AssignedTo:  rrow.AssignedTo,
			CreatedBy:   rrow.CreatedBy,
			CreatedAt:   rrow.CreatedAt,
			UpdatedAt:   rrow.UpdatedAt,
		})
	}
	return tasks, nil
}

func (r *PostgresRepository) ListAllTasks(ctx context.Context) ([]domain.Task, error) {
	return r.listTasks(ctx, taskSelect+" ORDER BY t.created_at DESC")
}

func (r *PostgresRepository) ListTasksByExecutor(ctx context.Context, userID uuid.UUID) ([]domain.Task, error) {
	return r.listTasks(ctx, taskSelect+" WHERE ut.user_id = $1 ORDER BY t.created_at DESC", userID)
}

func (r *PostgresRepository) UpdateTask(ctx context.Context, task domain.Task) (domain.Task, error) {
	var ret updatedAtRow
	if err := pgxscan.Get(ctx, r.db, &ret, `
        UPDATE tasks
        SET title = $2,
            description = $3,
            due_date = $4,
            updated_at = now()
        WHERE id = $1
        RETURNING updated_at`,
		task.ID,
		task.Title,
		task.Description,
		task.DueDate,
	); err != nil {
		return domain.Task{}, mapPostgresError(err)
	}
	task.UpdatedAt = ret.UpdatedAt
	return task, nil
}

func (r *PostgresRepository) UpdateTaskStatus(ctx context.Context, id uuid.UUID, status domain.TaskStatus) error {
	tag, err := r.db.Exec(ctx, `
        UPDATE tasks
        SET status = $2,
            updated_at = now()
        WHERE id = $1`,
		id,
		status,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) DeleteTask(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) AddTaskComment(ctx context.Context, comment domain.Comment) (domain.Comment, error) {
	var created createdCommentRow
	if err := pgxscan.Get(ctx, r.db, &created, `
		INSERT INTO task_comments(task_id, user_id, comment)
		VALUES($1, $2, $3)
		RETURNING id, created_at`,
		comment.TaskID,
		comment.UserID,
		comment.Comment,
	); err != nil {
		return domain.Comment{}, mapPostgresError(err)
	}
	comment.ID = created.ID
	comment.CreatedAt = created.CreatedAt
	return comment, nil
}

func (r *PostgresRepository) ListTaskComments(ctx context.Context, taskID uuid.UUID) ([]domain.Comment, error) {
	var rows []commentRow
	if err := pgxscan.Select(ctx, r.db, &rows, `
		SELECT id, task_id, user_id, comment, created_at
		FROM task_comments
		WHERE task_id = $1
		ORDER BY created_at`, taskID); err != nil {
		return nil, mapPostgresError(err)
	}
	out := make([]domain.Comment, 0, len(rows))
	for _, rrow := range rows {
		out = append(out, domain.Comment{
			ID:        rrow.ID,
			TaskID:    rrow.TaskID,
			UserID:    rrow.UserID,
			Comment:   rrow.Comment,
			CreatedAt: rrow.CreatedAt,
		})
	}
	return out, nil
}
