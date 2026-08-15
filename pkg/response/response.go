package response

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"delay-scheduler/internal/model"
)

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

type TaskCreateResponse struct {
	Status      string `json:"status"`
	ID          string `json:"id"`
	ScheduledAt string `json:"scheduled_at"`
}

type TaskQueryResponse struct {
	ID          string  `json:"id"`
	Status      string  `json:"status"`
	ScheduledAt string  `json:"scheduled_at"`
	ExecutedAt  *string `json:"executed_at,omitempty"`
	Payload     string  `json:"payload,omitempty"`
}

type TaskCancelResponse struct {
	Status string `json:"status"`
	ID     string `json:"id"`
}

type StatsResponse struct {
	TotalSubmitted    int     `json:"total_submitted"`
	Pending           int     `json:"pending"`
	Executed          int     `json:"executed"`
	Cancelled         int     `json:"cancelled"`
	RecentAvgDelayMs  float64 `json:"recent_avg_delay_ms"`
}

func WriteJSON(w http.ResponseWriter, statusCode int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	if v != nil {
		err := json.NewEncoder(w).Encode(v)
		if err != nil {
			http.Error(w, `{"error":"encode_failed","message":"failed to encode response"}`, http.StatusInternalServerError)
		}
	}
}

func WriteError(w http.ResponseWriter, statusCode int, errType string, message string) {
	resp := ErrorResponse{
		Error:   errType,
		Message: message,
		Code:    statusCode,
	}
	WriteJSON(w, statusCode, resp)
}

func WriteErrorf(w http.ResponseWriter, statusCode int, errType string, format string, args ...interface{}) {
	WriteError(w, statusCode, errType, fmt.Sprintf(format, args...))
}

func WriteTaskCreated(w http.ResponseWriter, task *model.Task) {
	resp := TaskCreateResponse{
		Status:      "accepted",
		ID:          task.ID,
		ScheduledAt: task.ScheduledAt.Format(time.RFC3339),
	}
	WriteJSON(w, http.StatusCreated, resp)
}

func WriteTaskQuery(w http.ResponseWriter, task *model.Task) {
	resp := TaskQueryResponse{
		ID:          task.ID,
		Status:      string(task.Status),
		ScheduledAt: task.ScheduledAt.Format(time.RFC3339),
		Payload:     task.Payload,
	}
	if task.ExecutedAt != nil {
		t := task.ExecutedAt.Format(time.RFC3339)
		resp.ExecutedAt = &t
	}
	WriteJSON(w, http.StatusOK, resp)
}

func WriteTaskCancelled(w http.ResponseWriter, id string) {
	resp := TaskCancelResponse{
		Status: "cancelled",
		ID:     id,
	}
	WriteJSON(w, http.StatusOK, resp)
}

func WriteStats(w http.ResponseWriter, stats StatsResponse) {
	WriteJSON(w, http.StatusOK, stats)
}

func ParseTaskIDFromPath(path string, prefix string) (string, error) {
	trimmed := strings.TrimPrefix(path, prefix)
	trimmed = strings.TrimPrefix(trimmed, "/")
	if trimmed == "" {
		return "", fmt.Errorf("task id is required")
	}
	parts := strings.SplitN(trimmed, "/", 2)
	return parts[0], nil
}

func ReadJSONBody(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func MethodNotAllowed(w http.ResponseWriter, allowedMethods ...string) {
	w.Header().Set("Allow", strings.Join(allowedMethods, ", "))
	WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed",
		fmt.Sprintf("allowed methods: %s", strings.Join(allowedMethods, ", ")))
}

func NotFound(w http.ResponseWriter, resource string) {
	WriteError(w, http.StatusNotFound, "not_found",
		fmt.Sprintf("%s not found", resource))
}

func BadRequest(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusBadRequest, "bad_request", message)
}

func InternalError(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusInternalServerError, "internal_error", message)
}

func Conflict(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusConflict, "conflict", message)
}

func UnprocessableEntity(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusUnprocessableEntity, "unprocessable_entity", message)
}

func TooManyRequests(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusTooManyRequests, "too_many_requests", message)
}

func getClientIP(r *http.Request) string {
	forwarded := r.Header.Get("X-Forwarded-For")
	if forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}
	realIP := r.Header.Get("X-Real-IP")
	if realIP != "" {
		return realIP
	}
	return r.RemoteAddr
}
