package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"delay-scheduler/internal/model"
	"delay-scheduler/internal/store"
	"delay-scheduler/pkg/logger"
	"delay-scheduler/pkg/response"
)

type TaskHandler struct {
	store  *store.MemoryStore
	logger *logger.Logger
}

func NewTaskHandler(st *store.MemoryStore, log *logger.Logger) *TaskHandler {
	return &TaskHandler{
		store:  st,
		logger: log,
	}
}

func (h *TaskHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	switch r.Method {
	case http.MethodPost:
		if path == "/task" || path == "/task/" {
			h.CreateTask(w, r)
			return
		}
		response.MethodNotAllowed(w, http.MethodPost)

	case http.MethodGet:
		if path == "/task" || path == "/task/" {
			h.ListTasks(w, r)
			return
		}
		if strings.HasPrefix(path, "/task/") {
			h.GetTask(w, r)
			return
		}
		response.NotFound(w, "task")

	case http.MethodDelete:
		if strings.HasPrefix(path, "/task/") {
			h.CancelTask(w, r)
			return
		}
		response.MethodNotAllowed(w, http.MethodDelete)

	default:
		response.MethodNotAllowed(w, http.MethodGet, http.MethodPost, http.MethodDelete)
	}
}

func (h *TaskHandler) CreateTask(w http.ResponseWriter, r *http.Request) {
	var req model.CreateTaskRequest
	if err := response.ReadJSONBody(r, &req); err != nil {
		h.logger.Warn("Invalid create task request: %v", err)
		response.BadRequest(w, err.Error())
		return
	}

	if err := req.Validate(); err != nil {
		h.logger.Warn("Task validation failed: %v", err)
		response.BadRequest(w, err.Error())
		return
	}

	task := model.NewTask(&req)
	h.logger.Info("Creating task: id=%s, delay_sec=%d, scheduled_at=%v",
		task.ID, task.DelaySec, task.ScheduledAt)

	if err := h.store.AddTask(task); err != nil {
		if strings.Contains(err.Error(), "already exists") {
			h.logger.Warn("Task already exists: %s", task.ID)
			response.Conflict(w, err.Error())
			return
		}
		h.logger.Error("Failed to add task: %v", err)
		response.InternalError(w, "failed to create task")
		return
	}

	h.logger.Info("Task created successfully: id=%s, scheduled_at=%v", task.ID, task.ScheduledAt)
	response.WriteTaskCreated(w, task)
}

func (h *TaskHandler) GetTask(w http.ResponseWriter, r *http.Request) {
	id, err := response.ParseTaskIDFromPath(r.URL.Path, "/task")
	if err != nil {
		response.BadRequest(w, err.Error())
		return
	}

	h.logger.Debug("Querying task: %s", id)
	task, err := h.store.GetTask(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.logger.Warn("Task not found: %s", id)
			response.NotFound(w, fmt.Sprintf("task %s", id))
			return
		}
		h.logger.Error("Failed to get task: %v", err)
		response.InternalError(w, "failed to get task")
		return
	}

	h.logger.Debug("Task found: id=%s, status=%s", task.ID, task.Status)
	response.WriteTaskQuery(w, task)
}

func (h *TaskHandler) CancelTask(w http.ResponseWriter, r *http.Request) {
	id, err := response.ParseTaskIDFromPath(r.URL.Path, "/task")
	if err != nil {
		response.BadRequest(w, err.Error())
		return
	}

	h.logger.Info("Cancelling task: %s", id)
	task, err := h.store.GetTask(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.logger.Warn("Task not found for cancellation: %s", id)
			response.NotFound(w, fmt.Sprintf("task %s", id))
			return
		}
		h.logger.Error("Failed to get task for cancellation: %v", err)
		response.InternalError(w, "failed to get task")
		return
	}

	if !task.IsPending() {
		h.logger.Warn("Cannot cancel task %s, status is %s", id, task.Status)
		response.BadRequest(w, fmt.Sprintf("cannot cancel task with status: %s", task.Status))
		return
	}

	if err := h.store.CancelTask(id); err != nil {
		h.logger.Error("Failed to cancel task: %v", err)
		response.InternalError(w, "failed to cancel task")
		return
	}

	h.logger.Info("Task cancelled successfully: id=%s", id)
	response.WriteTaskCancelled(w, id)
}

func (h *TaskHandler) ListTasks(w http.ResponseWriter, r *http.Request) {
	h.logger.Debug("Listing all tasks")

	allTasks := h.store.GetAllTasks()
	taskList := model.NewTaskList(allTasks)

	response.WriteJSON(w, http.StatusOK, taskList)
}

func (h *TaskHandler) ValidateTaskID(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("task id cannot be empty")
	}
	if len(id) > 256 {
		return fmt.Errorf("task id too long: %d characters", len(id))
	}
	return nil
}

func (h *TaskHandler) ValidateDelay(delaySec int) error {
	if delaySec < 0 {
		return fmt.Errorf("delay cannot be negative")
	}
	if delaySec > 365*24*3600 {
		return fmt.Errorf("delay cannot exceed 1 year")
	}
	return nil
}

func (h *TaskHandler) ParseDelayFromRequest(r *http.Request) (int, error) {
	var req model.CreateTaskRequest
	if err := response.ReadJSONBody(r, &req); err != nil {
		return 0, fmt.Errorf("invalid request body: %w", err)
	}
	return req.DelaySec, nil
}

func (h *TaskHandler) HandleTaskByID(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodGet:
		h.GetTaskByID(w, r, id)
	case http.MethodDelete:
		h.CancelTaskByID(w, r, id)
	default:
		response.MethodNotAllowed(w, http.MethodGet, http.MethodDelete)
	}
}

func (h *TaskHandler) GetTaskByID(w http.ResponseWriter, r *http.Request, id string) {
	task, err := h.store.GetTask(id)
	if err != nil {
		response.NotFound(w, fmt.Sprintf("task %s", id))
		return
	}
	response.WriteTaskQuery(w, task)
}

func (h *TaskHandler) CancelTaskByID(w http.ResponseWriter, r *http.Request, id string) {
	if err := h.store.CancelTask(id); err != nil {
		response.BadRequest(w, err.Error())
		return
	}
	response.WriteTaskCancelled(w, id)
}

func (h *TaskHandler) HandleTaskStatusUpdate(w http.ResponseWriter, r *http.Request, id string, newStatus model.TaskStatus) {
	task, err := h.store.GetTask(id)
	if err != nil {
		response.NotFound(w, fmt.Sprintf("task %s", id))
		return
	}

	now := time.Now()
	switch newStatus {
	case model.StatusExecuted:
		task.Status = model.StatusExecuted
		task.ExecutedAt = &now
	case model.StatusCancelled:
		task.Status = model.StatusCancelled
	}

	response.WriteTaskQuery(w, task)
}

func (h *TaskHandler) GetStore() *store.MemoryStore {
	return h.store
}

func (h *TaskHandler) Logger() *logger.Logger {
	return h.logger
}
