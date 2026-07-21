package http

import (
	"errors"
	"net/http"
	"strings"

	"gov.cl/task-service/internal/core/dto"
	"gov.cl/task-service/internal/ports"
	"gov.cl/task-service/internal/usecase"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const claimsContextKey = "claims"

type Handler struct {
	usecase *usecase.Usecase
}

func NewHandler(u *usecase.Usecase) *Handler {
	return &Handler{usecase: u}
}

func respondError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, usecase.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, usecase.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, ports.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ports.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, usecase.ErrExpiredTask),
		errors.Is(err, usecase.ErrInvalidTransition):
		status = http.StatusUnprocessableEntity
	}

	c.JSON(status, gin.H{"error": err.Error()})
}

func bindJSON[T any](c *gin.Context) (T, bool) {
	var request T
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid request payload",
			"details": err.Error(),
		})
		return request, false
	}
	return request, true
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return uuid.Nil, false
	}
	return id, true
}

func currentClaims(c *gin.Context) usecase.Claims {
	return c.MustGet(claimsContextKey).(usecase.Claims)
}

func (h *Handler) Auth(expectedPurpose string) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			respondError(c, usecase.ErrUnauthorized)
			c.Abort()
			return
		}

		claims, err := h.usecase.ValidateToken(
			c.Request.Context(),
			parts[1],
			expectedPurpose,
		)
		if err != nil {
			respondError(c, err)
			c.Abort()
			return
		}

		c.Set(claimsContextKey, claims)
		c.Next()
	}
}

func (h *Handler) Login(c *gin.Context) {
	request, ok := bindJSON[dto.LoginRequest](c)
	if !ok {
		return
	}
	response, err := h.usecase.Login(c.Request.Context(), request)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, response)
}

// Remaining handlers mirror previous behavior but call into usecase

func (h *Handler) Router() *gin.Engine {
	r := gin.Default()
	v1 := r.Group("/api/v1")
	v1.POST("/login", h.Login)
	v1.POST("/logout", h.Auth("access"), h.Logout)
	v1.POST("/users", h.Auth("access"), h.CreateUser)
	v1.PUT("/users/password", h.Auth("password_change"), h.ChangePassword)

	tasks := v1.Group("/tasks")
	tasks.Use(h.Auth("access"))
	tasks.GET("", h.ListTasks)
	tasks.POST("", h.CreateTask)
	tasks.GET(":id", h.GetTask)
	tasks.PUT(":id", h.UpdateTask)
	tasks.PATCH(":id/status", h.UpdateTaskStatus)
	tasks.DELETE(":id", h.DeleteTask)
	tasks.GET(":id/comments", h.ListTaskComments)
	tasks.POST(":id/comments", h.AddTaskComment)
	return r
}

func (h *Handler) Logout(c *gin.Context) {
	claims := currentClaims(c)
	if err := h.usecase.Logout(c.Request.Context(), claims); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h *Handler) ChangePassword(c *gin.Context) {
	claims := currentClaims(c)
	req, ok := bindJSON[dto.ChangePasswordRequest](c)
	if !ok {
		return
	}
	if err := h.usecase.ChangePassword(c.Request.Context(), claims.UserID, req); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h *Handler) CreateUser(c *gin.Context) {
	claims := currentClaims(c)
	req, ok := bindJSON[dto.CreateUserRequest](c)
	if !ok {
		return
	}
	user, err := h.usecase.CreateUser(c.Request.Context(), claims, req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"id":                   user.ID,
		"username":             user.Username,
		"full_name":            user.FullName,
		"roles":                user.Roles,
		"active":               user.Active,
		"must_change_password": user.MustChangePassword,
	})
}

func (h *Handler) CreateTask(c *gin.Context) {
	claims := currentClaims(c)
	req, ok := bindJSON[dto.CreateTaskRequest](c)
	if !ok {
		return
	}
	task, err := h.usecase.CreateTask(c.Request.Context(), claims, req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, task)
}

func (h *Handler) ListTasks(c *gin.Context) {
	claims := currentClaims(c)
	tasks, err := h.usecase.ListTasks(c.Request.Context(), claims)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, tasks)
}

func (h *Handler) GetTask(c *gin.Context) {
	claims := currentClaims(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	task, err := h.usecase.GetTask(c.Request.Context(), claims, id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *Handler) UpdateTask(c *gin.Context) {
	claims := currentClaims(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	req, ok := bindJSON[dto.UpdateTaskRequest](c)
	if !ok {
		return
	}
	task, err := h.usecase.UpdateTask(c.Request.Context(), claims, id, req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *Handler) UpdateTaskStatus(c *gin.Context) {
	claims := currentClaims(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	req, ok := bindJSON[dto.UpdateTaskStatusRequest](c)
	if !ok {
		return
	}
	if err := h.usecase.UpdateTaskStatus(c.Request.Context(), claims, id, req); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h *Handler) DeleteTask(c *gin.Context) {
	claims := currentClaims(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.usecase.DeleteTask(c.Request.Context(), claims, id); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListTaskComments(c *gin.Context) {
	claims := currentClaims(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	comments, err := h.usecase.ListTaskComments(c.Request.Context(), claims, id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, comments)
}

func (h *Handler) AddTaskComment(c *gin.Context) {
	claims := currentClaims(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	req, ok := bindJSON[dto.AddCommentRequest](c)
	if !ok {
		return
	}
	comment, err := h.usecase.AddTaskComment(c.Request.Context(), claims, id, req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, comment)
}
