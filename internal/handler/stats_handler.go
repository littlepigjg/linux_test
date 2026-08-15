package handler

import (
	"net/http"
	"time"

	"delay-scheduler/internal/model"
	"delay-scheduler/internal/scheduler"
	"delay-scheduler/internal/store"
	"delay-scheduler/pkg/logger"
	"delay-scheduler/pkg/response"
)

type StatsHandler struct {
	store     *store.MemoryStore
	scheduler *scheduler.Scheduler
	logger    *logger.Logger
}

func NewStatsHandler(st *store.MemoryStore, sched *scheduler.Scheduler, log *logger.Logger) *StatsHandler {
	return &StatsHandler{
		store:     st,
		scheduler: sched,
		logger:    log,
	}
}

func (h *StatsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.MethodNotAllowed(w, http.MethodGet)
		return
	}

	h.HandleGetStats(w, r)
}

func (h *StatsHandler) HandleGetStats(w http.ResponseWriter, r *http.Request) {
	h.logger.Debug("Fetching stats")

	stats, err := h.store.GetStats()
	if err != nil {
		h.logger.Error("Failed to get stats: %v", err)
		response.InternalError(w, "failed to get stats")
		return
	}

	resp := response.StatsResponse{
		TotalSubmitted:    stats.TotalSubmitted,
		Pending:           stats.Pending,
		Executed:          stats.Executed,
		Cancelled:         stats.Cancelled,
		RecentAvgDelayMs:  stats.RecentAvgDelayMs,
	}

	h.logger.Debug("Stats returned: total=%d, pending=%d, executed=%d, cancelled=%d",
		stats.TotalSubmitted, stats.Pending, stats.Executed, stats.Cancelled)

	response.WriteStats(w, resp)
}

func (h *StatsHandler) GetDetailedStats() map[string]interface{} {
	basicStats, err := h.store.GetStats()
	if err != nil {
		h.logger.Error("Failed to get stats for detailed view: %v", err)
		return map[string]interface{}{
			"error": "failed to get stats",
		}
	}

	totalTasks := h.store.TotalTasks()
	executedTimes := h.store.GetExecutedTimes()

	var avgDelayMs float64
	if len(executedTimes) > 0 {
		var totalMs int64
		for _, d := range executedTimes {
			totalMs += d.Milliseconds()
		}
		avgDelayMs = float64(totalMs) / float64(len(executedTimes))
	}

	var maxDelayMs int64
	var minDelayMs int64
	for i, d := range executedTimes {
		ms := d.Milliseconds()
		if i == 0 || ms > maxDelayMs {
			maxDelayMs = ms
		}
		if i == 0 || ms < minDelayMs {
			minDelayMs = ms
		}
	}

	schedulerStatus := h.scheduler.GetSchedulerStatus()

	return map[string]interface{}{
		"basic_stats":       basicStats,
		"total_tasks":       totalTasks,
		"total_executions":  len(executedTimes),
		"avg_delay_ms":      avgDelayMs,
		"max_delay_ms":      maxDelayMs,
		"min_delay_ms":      minDelayMs,
		"scheduler_status":  schedulerStatus,
		"uptime_seconds":    int64(h.store.Uptime().Seconds()),
	}
}

func (h *StatsHandler) Uptime() time.Duration {
	return h.store.Uptime()
}

func (h *StatsHandler) FormatUptime(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if days > 0 {
		return time.Date(0, 0, days, hours, minutes, seconds, 0, time.UTC).Format("15:04:05")
	}
	return time.Date(0, 0, 0, hours, minutes, seconds, 0, time.UTC).Format("15:04:05")
}

func (h *StatsHandler) GetTaskStatsByStatus(status model.TaskStatus) map[string]interface{} {
	count := h.store.GetTaskCountByStatus(status)
	return map[string]interface{}{
		"status": string(status),
		"count":  count,
	}
}

func (h *StatsHandler) SearchTasks(keyword string) map[string]interface{} {
	results := h.store.SearchTasksByID(keyword)
	return map[string]interface{}{
		"keyword": keyword,
		"count":   len(results),
		"tasks":   results,
	}
}

func (h *StatsHandler) GetRecentExecutions(count int) map[string]interface{} {
	if count <= 0 || count > 100 {
		count = 10
	}

	executedTimes := h.store.GetExecutedTimes()
	if len(executedTimes) == 0 {
		return map[string]interface{}{
			"count":   0,
			"results": []interface{}{},
		}
	}

	startIdx := 0
	if len(executedTimes) > count {
		startIdx = len(executedTimes) - count
	}

	recent := executedTimes[startIdx:]
	results := make([]map[string]interface{}, len(recent))
	for i, d := range recent {
		results[i] = map[string]interface{}{
			"index":       startIdx + i,
			"delay_ms":    d.Milliseconds(),
			"delay_human": d.String(),
		}
	}

	return map[string]interface{}{
		"count":   len(results),
		"results": results,
	}
}

func (h *StatsHandler) GetSystemInfo() map[string]interface{} {
	return map[string]interface{}{
		"service":    "delay-scheduler",
		"version":    "1.0.0",
		"store_type": "memory",
	}
}

func (h *StatsHandler) HandleHealthCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.MethodNotAllowed(w, http.MethodGet)
		return
	}

	now := time.Now()
	stats, err := h.store.GetStats()
	if err != nil {
		response.WriteJSON(w, http.StatusServiceUnavailable, map[string]interface{}{
			"status":   "unhealthy",
			"reason":   "failed to get store stats",
			"timestamp": now.Format(time.RFC3339),
		})
		return
	}

	schedulerRunning := h.scheduler.IsRunning()
	if !schedulerRunning {
		response.WriteJSON(w, http.StatusServiceUnavailable, map[string]interface{}{
			"status":   "unhealthy",
			"reason":   "scheduler is not running",
			"timestamp": now.Format(time.RFC3339),
		})
		return
	}

	response.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"status":      "healthy",
		"total_stats": stats,
		"uptime_ms":   h.store.Uptime().Milliseconds(),
		"timestamp":   now.Format(time.RFC3339),
	})
}

func (h *StatsHandler) HandleReadyCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.MethodNotAllowed(w, http.MethodGet)
		return
	}

	schedulerRunning := h.scheduler.IsRunning()
	if !schedulerRunning {
		response.WriteJSON(w, http.StatusServiceUnavailable, map[string]interface{}{
			"ready": false,
			"reason": "scheduler is not running",
		})
		return
	}

	response.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"ready":   true,
		"message": "service is ready to accept requests",
	})
}
