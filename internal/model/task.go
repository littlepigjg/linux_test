package model

import (
	"fmt"
	"strings"
	"time"
)

type TaskStatus string

const (
	StatusPending   TaskStatus = "pending"
	StatusExecuted  TaskStatus = "executed"
	StatusCancelled TaskStatus = "cancelled"
)

func (s TaskStatus) IsValid() bool {
	switch s {
	case StatusPending, StatusExecuted, StatusCancelled:
		return true
	default:
		return false
	}
}

func (s TaskStatus) String() string {
	return string(s)
}

type Task struct {
	ID          string     `json:"id"`
	DelaySec    int        `json:"delay_sec"`
	Payload     string     `json:"payload,omitempty"`
	Status      TaskStatus `json:"status"`
	ScheduledAt time.Time  `json:"scheduled_at"`
	ExecutedAt  *time.Time `json:"executed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	AccessCount int        `json:"access_count,omitempty"`
}

type CreateTaskRequest struct {
	ID       string `json:"id"`
	DelaySec int    `json:"delay_sec"`
	Payload  string `json:"payload,omitempty"`
}

func (r *CreateTaskRequest) Validate() error {
	if strings.TrimSpace(r.ID) == "" {
		return fmt.Errorf("task id is required and cannot be empty")
	}
	if len(r.ID) > 256 {
		return fmt.Errorf("task id must not exceed 256 characters")
	}
	if r.DelaySec < 0 {
		return fmt.Errorf("delay_sec must be non-negative, got %d", r.DelaySec)
	}
	if r.DelaySec > 365*24*3600 {
		return fmt.Errorf("delay_sec must not exceed 31536000 (1 year), got %d", r.DelaySec)
	}
	if len(r.Payload) > 1024*1024 {
		return fmt.Errorf("payload must not exceed 1MB")
	}
	return nil
}

func NewTask(req *CreateTaskRequest) *Task {
	now := time.Now()
	scheduledAt := now.Add(time.Duration(req.DelaySec) * time.Second)
	return &Task{
		ID:          req.ID,
		DelaySec:    req.DelaySec,
		Payload:     req.Payload,
		Status:      StatusPending,
		ScheduledAt: scheduledAt,
		CreatedAt:   now,
	}
}

func (t *Task) IsPending() bool {
	return t.Status == StatusPending
}

func (t *Task) IsExecuted() bool {
	return t.Status == StatusExecuted
}

func (t *Task) IsCancelled() bool {
	return t.Status == StatusCancelled
}

func (t *Task) MarkExecuted() {
	now := time.Now()
	t.Status = StatusExecuted
	t.ExecutedAt = &now
}

func (t *Task) MarkCancelled() {
	t.Status = StatusCancelled
}

func (t *Task) DelayDuration() time.Duration {
	return time.Duration(t.DelaySec) * time.Second
}

func (t *Task) ActualDelayMs() int64 {
	if t.ExecutedAt == nil {
		return 0
	}
	return t.ExecutedAt.Sub(t.CreatedAt).Milliseconds()
}

func (t *Task) ReadyToExecute() bool {
	if !t.IsPending() {
		return false
	}
	return time.Now().After(t.ScheduledAt)
}

type TaskList struct {
	TotalCount int     `json:"total_count"`
	Items      []*Task `json:"items"`
}

func NewTaskList(tasks []*Task) *TaskList {
	return &TaskList{
		TotalCount: len(tasks),
		Items:      tasks,
	}
}

type TaskFilter struct {
	Status   TaskStatus
	SearchID string
	Limit    int
	Offset   int
}

func NewTaskFilter() *TaskFilter {
	return &TaskFilter{
		Limit:  100,
		Offset: 0,
	}
}

func (f *TaskFilter) Validate() error {
	if f.Limit < 0 {
		return fmt.Errorf("limit must be non-negative")
	}
	if f.Offset < 0 {
		return fmt.Errorf("offset must be non-negative")
	}
	if f.Status != "" && !f.Status.IsValid() {
		return fmt.Errorf("invalid task status: %s", f.Status)
	}
	return nil
}

type ExecutionRecord struct {
	TaskID    string        `json:"task_id"`
	DelayMs   int64         `json:"delay_ms"`
	ExecutedAt time.Time    `json:"executed_at"`
}

type Stats struct {
	TotalSubmitted    int     `json:"total_submitted"`
	Pending           int     `json:"pending"`
	Executed          int     `json:"executed"`
	Cancelled         int     `json:"cancelled"`
	RecentAvgDelayMs  float64 `json:"recent_avg_delay_ms"`
}

func (s *Stats) Validate() error {
	if s.TotalSubmitted < 0 {
		return fmt.Errorf("total_submitted must be non-negative")
	}
	if s.Pending < 0 {
		return fmt.Errorf("pending must be non-negative")
	}
	if s.Executed < 0 {
		return fmt.Errorf("executed must be non-negative")
	}
	if s.Cancelled < 0 {
		return fmt.Errorf("cancelled must be non-negative")
	}
	return nil
}

type SchedulerConfig struct {
	ScanInterval time.Duration
	MaxWorkers   int
	QueueSize    int
}

func DefaultSchedulerConfig() *SchedulerConfig {
	return &SchedulerConfig{
		ScanInterval: 1 * time.Second,
		MaxWorkers:   10,
		QueueSize:    1000,
	}
}
