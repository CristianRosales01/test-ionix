package postgres

import (
	"context"
	"errors"
	"time"

	"gov.cl/task-service/internal/core/domain"
	"gov.cl/task-service/internal/ports"

	"github.com/google/uuid"
	"github.com/jackc/pgconn"
	"gorm.io/gorm"
)

type PostgresRepository struct {
	db *gorm.DB
}

func NewPostgresRepository(db *gorm.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// GORM models moved to types.go

func mapPostgresError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ports.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ports.ErrConflict
	}
	return err
}

func (r *PostgresRepository) scanUser(ctx context.Context, query string, args ...any) (domain.User, error) {
	var rows []userWithRole
	// Use GORM query builder with joins instead of raw SQL execution
	dbq := r.db.WithContext(ctx).Table("users u").Select("u.id, u.username, u.full_name, u.password_hash, u.must_change_password, u.active, r.code as code").Joins("JOIN user_roles ur ON ur.user_id = u.id").Joins("JOIN roles r ON r.id = ur.role_id")
	if query != "" {
		dbq = dbq.Where(query, args...)
	}
	if err := dbq.Scan(&rows).Error; err != nil {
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
	return r.scanUser(ctx, "lower(u.username) = lower(?)", username)
}

func (r *PostgresRepository) FindUserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return r.scanUser(ctx, "u.id = ?", id)
}

func (r *PostgresRepository) CreateUser(ctx context.Context, user domain.User, roles []domain.Role) (domain.User, error) {
	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return domain.User{}, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	um := userModel{
		Username:           user.Username,
		FullName:           user.FullName,
		PasswordHash:       user.PasswordHash,
		MustChangePassword: true,
	}
	if err := tx.Create(&um).Error; err != nil {
		tx.Rollback()
		return domain.User{}, mapPostgresError(err)
	}
	user.ID = um.ID
	user.Active = um.Active

	for _, role := range roles {
		var rm roleModel
		if err := tx.Where("code = ?", role).First(&rm).Error; err != nil {
			tx.Rollback()
			return domain.User{}, ports.ErrNotFound
		}
		urm := userRoleModel{UserID: user.ID, RoleID: rm.ID}
		if err := tx.Create(&urm).Error; err != nil {
			tx.Rollback()
			return domain.User{}, mapPostgresError(err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return domain.User{}, err
	}

	user.Roles = roles
	user.MustChangePassword = true
	return user, nil
}

func (r *PostgresRepository) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	res := r.db.WithContext(ctx).Model(&userModel{}).Where("id = ? AND active", id).Updates(map[string]any{
		"password_hash":        passwordHash,
		"must_change_password": false,
		"updated_at":           gorm.Expr("now()"),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) UserHasRole(ctx context.Context, id uuid.UUID, role domain.Role) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Table("user_roles ur").Joins("JOIN roles r ON r.id = ur.role_id").Where("ur.user_id = ? AND r.code = ?", id, role).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *PostgresRepository) CreateSession(
	ctx context.Context,
	id, userID uuid.UUID,
	tokenHash string,
	expiresAt time.Time,
) error {
	res := r.db.WithContext(ctx).Exec(`
		INSERT INTO sessions(id, user_id, token_hash, expires_at)
		VALUES(?, ?, ?, ?)`,
		id,
		userID,
		tokenHash,
		expiresAt,
	)
	return res.Error
}

func (r *PostgresRepository) IsSessionActive(
	ctx context.Context,
	id uuid.UUID,
	tokenHash string,
	now time.Time,
) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Table("sessions").Where("id = ? AND token_hash = ? AND revoked_at IS NULL AND expires_at > ?", id, tokenHash, now).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *PostgresRepository) RevokeSession(
	ctx context.Context,
	id, userID uuid.UUID,
	now time.Time,
) error {
	res := r.db.WithContext(ctx).Exec(`
		UPDATE sessions
		SET revoked_at = ?
		WHERE id = ?
		  AND user_id = ?
		  AND revoked_at IS NULL`,
		now,
		id,
		userID,
	)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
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
	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return domain.Task{}, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	tm := taskModel{
		Title:       task.Title,
		Description: task.Description,
		DueDate:     task.DueDate,
		CreatedBy:   task.CreatedBy,
	}
	if err := tx.Create(&tm).Error; err != nil {
		tx.Rollback()
		return domain.Task{}, mapPostgresError(err)
	}
	task.ID = tm.ID
	task.Status = domain.TaskStatus(tm.Status)
	task.CreatedAt = tm.CreatedAt
	task.UpdatedAt = tm.UpdatedAt

	ut := userTaskModel{UserID: executorID, TaskID: task.ID, AssignedBy: assignedBy}
	if err := tx.Create(&ut).Error; err != nil {
		tx.Rollback()
		return domain.Task{}, mapPostgresError(err)
	}

	if err := tx.Commit().Error; err != nil {
		return domain.Task{}, err
	}

	task.AssignedTo = executorID
	return task, nil
}

func (r *PostgresRepository) FindTaskByID(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	var row taskWithAssigned
	dbq := r.db.WithContext(ctx).Table("tasks t").Select("t.id, t.title, t.description, t.due_date, t.status, ut.user_id, t.created_by, t.created_at, t.updated_at").Joins("JOIN user_tasks ut ON ut.task_id = t.id").Where("t.id = ?", id)
	if err := dbq.Scan(&row).Error; err != nil {
		return domain.Task{}, mapPostgresError(err)
	}
	if row.ID == uuid.Nil {
		return domain.Task{}, ports.ErrNotFound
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
	var rows []taskWithAssigned
	// Use GORM builder with joins for listing tasks
	dbq := r.db.WithContext(ctx).Table("tasks t").Select("t.id, t.title, t.description, t.due_date, t.status, ut.user_id, t.created_by, t.created_at, t.updated_at").Joins("JOIN user_tasks ut ON ut.task_id = t.id")
	if query != "" {
		dbq = dbq.Where(query, args...)
	}
	if err := dbq.Scan(&rows).Error; err != nil {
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
	var rows []taskWithAssigned
	dbq := r.db.WithContext(ctx).Table("tasks t").Select("t.id, t.title, t.description, t.due_date, t.status, ut.user_id, t.created_by, t.created_at, t.updated_at").Joins("JOIN user_tasks ut ON ut.task_id = t.id").Order("t.created_at DESC")
	if err := dbq.Scan(&rows).Error; err != nil {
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

func (r *PostgresRepository) ListTasksByExecutor(ctx context.Context, userID uuid.UUID) ([]domain.Task, error) {
	var rows []taskWithAssigned
	dbq := r.db.WithContext(ctx).Table("tasks t").Select("t.id, t.title, t.description, t.due_date, t.status, ut.user_id, t.created_by, t.created_at, t.updated_at").Joins("JOIN user_tasks ut ON ut.task_id = t.id").Where("ut.user_id = ?", userID).Order("t.created_at DESC")
	if err := dbq.Scan(&rows).Error; err != nil {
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

func (r *PostgresRepository) UpdateTask(ctx context.Context, task domain.Task) (domain.Task, error) {
	res := r.db.WithContext(ctx).Model(&taskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"title":       task.Title,
		"description": task.Description,
		"due_date":    task.DueDate,
		"updated_at":  gorm.Expr("now()"),
	})
	if res.Error != nil {
		return domain.Task{}, mapPostgresError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.Task{}, ports.ErrNotFound
	}
	var tm taskModel
	if err := r.db.WithContext(ctx).Select("updated_at").Where("id = ?", task.ID).First(&tm).Error; err != nil {
		return domain.Task{}, mapPostgresError(err)
	}
	task.UpdatedAt = tm.UpdatedAt
	return task, nil
}

func (r *PostgresRepository) UpdateTaskStatus(ctx context.Context, id uuid.UUID, status domain.TaskStatus) error {
	res := r.db.WithContext(ctx).Model(&taskModel{}).Where("id = ?", id).Updates(map[string]any{
		"status":     status,
		"updated_at": gorm.Expr("now()"),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) DeleteTask(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&taskModel{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) AddTaskComment(ctx context.Context, comment domain.Comment) (domain.Comment, error) {
	cm := taskCommentModel{
		TaskID:  comment.TaskID,
		UserID:  comment.UserID,
		Comment: comment.Comment,
	}
	if err := r.db.WithContext(ctx).Create(&cm).Error; err != nil {
		return domain.Comment{}, mapPostgresError(err)
	}
	comment.ID = cm.ID
	comment.CreatedAt = cm.CreatedAt
	return comment, nil
}

func (r *PostgresRepository) ListTaskComments(ctx context.Context, taskID uuid.UUID) ([]domain.Comment, error) {
	var cms []taskCommentModel
	if err := r.db.WithContext(ctx).Where("task_id = ?", taskID).Order("created_at").Find(&cms).Error; err != nil {
		return nil, mapPostgresError(err)
	}
	out := make([]domain.Comment, 0, len(cms))
	for _, c := range cms {
		out = append(out, domain.Comment{
			ID:        c.ID,
			TaskID:    c.TaskID,
			UserID:    c.UserID,
			Comment:   c.Comment,
			CreatedAt: c.CreatedAt,
		})
	}
	return out, nil
}
