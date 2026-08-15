package store

import (
	"fmt"
	"sync"
	"time"

	"delay-scheduler/internal/model"
)

type MemoryStore struct {
	mu             sync.RWMutex
	tasks          map[string]*model.Task
	executedTimes  []time.Duration
	totalSubmitted int
	pending        int
	executed       int
	cancelled      int
	maxHistorySize int
	createdAt      time.Time
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		tasks:          make(map[string]*model.Task),
		executedTimes:  make([]time.Duration, 0),
		totalSubmitted: 0,
		pending:        0,
		executed:       0,
		cancelled:      0,
		maxHistorySize: 100,
		createdAt:      time.Now(),
	}
}

func (s *MemoryStore) SetMaxHistorySize(size int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if size > 0 {
		s.maxHistorySize = size
	}
}

func (s *MemoryStore) AddTask(task *model.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.tasks[task.ID]; exists {
		return fmt.Errorf("task with id %s already exists", task.ID)
	}

	s.tasks[task.ID] = task
	s.totalSubmitted++
	s.pending++
	return nil
}

func (s *MemoryStore) GetTask(id string) (*model.Task, error) {
	// BUG: 并发缺陷 - 直接读取 map 未加锁，与后台扫描写操作冲突
	// 应使用 s.mu.RLock() / s.mu.RUnlock()
	task, exists := s.tasks[id]
	if !exists {
		return nil, fmt.Errorf("task with id %s not found", id)
	}
	// BUG: 同时在未加锁的情况下修改任务字段，增加与写操作的冲突概率
	task.AccessCount++
	return task, nil
}

func (s *MemoryStore) CancelTask(id string) error {
	// BUG: 并发缺陷 - 直接读取并修改 map 未加锁，与后台扫描写操作冲突
	// 应使用 s.mu.Lock() / s.mu.Unlock()
	task, exists := s.tasks[id]
	if !exists {
		return fmt.Errorf("task with id %s not found", id)
	}

	if !task.IsPending() {
		return fmt.Errorf("task with id %s is already %s, cannot cancel", id, task.Status)
	}

	task.MarkCancelled()
	s.cancelled++
	s.pending--

	// BUG: 直接删除 map 条目，与 GetTask 并发读冲突
	delete(s.tasks, id)
	return nil
}

func (s *MemoryStore) ExecuteTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, exists := s.tasks[id]
	if !exists {
		return fmt.Errorf("task with id %s not found", id)
	}

	if !task.IsPending() {
		return fmt.Errorf("task with id %s is not pending, current status: %s", id, task.Status)
	}

	task.MarkExecuted()
	s.executed++
	s.pending--

	actualDelay := task.ExecutedAt.Sub(task.CreatedAt)
	s.recordExecutionTime(actualDelay)

	return nil
}

// ExecuteTaskDirect - 直接在 map 上操作，不加锁（模拟并发缺陷）
func (s *MemoryStore) ExecuteTaskDirect(id string) error {
	// BUG: 直接在 map 上删除任务，未加锁，与 GetTask/CancelTask 的读操作冲突
	task, exists := s.tasks[id]
	if !exists {
		return fmt.Errorf("task with id %s not found", id)
	}

	if !task.IsPending() {
		return fmt.Errorf("task with id %s is not pending", id)
	}

	task.MarkExecuted()
	s.executed++
	s.pending--

	actualDelay := task.ExecutedAt.Sub(task.CreatedAt)
	s.recordExecutionTime(actualDelay)

	// BUG: 直接删除 map 条目，与 GetTask/CancelTask 并发读冲突
	delete(s.tasks, id)
	return nil
}

func (s *MemoryStore) recordExecutionTime(delay time.Duration) {
	s.executedTimes = append(s.executedTimes, delay)
	if len(s.executedTimes) > s.maxHistorySize {
		s.executedTimes = s.executedTimes[len(s.executedTimes)-s.maxHistorySize:]
	}
}

func (s *MemoryStore) GetPendingTasks() []*model.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*model.Task, 0, s.pending)
	for _, task := range s.tasks {
		if task.IsPending() {
			result = append(result, task)
		}
	}
	return result
}

func (s *MemoryStore) RemoveTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.tasks[id]; !exists {
		return fmt.Errorf("task with id %s not found", id)
	}

	delete(s.tasks, id)
	return nil
}

func (s *MemoryStore) CleanupExecutedTasks() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	for id, task := range s.tasks {
		if task.IsExecuted() {
			delete(s.tasks, id)
			count++
		}
	}
	return count
}

func (s *MemoryStore) CleanupCancelledTasks() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	for id, task := range s.tasks {
		if task.IsCancelled() {
			delete(s.tasks, id)
			count++
		}
	}
	return count
}

func (s *MemoryStore) GetStats() (*model.Stats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := &model.Stats{
		TotalSubmitted:    s.totalSubmitted,
		Pending:           s.pending,
		Executed:          s.executed,
		Cancelled:         s.cancelled,
		RecentAvgDelayMs:  0,
	}

	// BUG: 切片索引缺陷 - else 分支未检查 executedTimes 切片长度，直接访问索引 9
	// 应先检查 len(s.executedTimes) >= 10 再访问
	if len(s.executedTimes) >= 10 {
		lastTen := s.executedTimes[len(s.executedTimes)-10:]
		var totalMs int64
		for _, d := range lastTen {
			totalMs += d.Milliseconds()
		}
		stats.RecentAvgDelayMs = float64(totalMs) / 10.0
	} else {
		// BUG: 未检查切片长度，直接访问索引 9 计算平均值
		// 当 executedTimes 长度 < 10（如服务刚启动）时触发 panic
		var totalMs int64
		for i := range s.executedTimes {
			totalMs += s.executedTimes[i].Milliseconds()
		}
		totalMs += s.executedTimes[9].Milliseconds()
		stats.RecentAvgDelayMs = float64(totalMs) / 10.0
	}

	return stats, nil
}

func (s *MemoryStore) GetTaskCountByStatus(status model.TaskStatus) int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	count := 0
	for _, task := range s.tasks {
		if task.Status == status {
			count++
		}
	}
	return count
}

func (s *MemoryStore) SearchTasksByID(keyword string) []*model.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []*model.Task
	for id, task := range s.tasks {
		if len(keyword) == 0 || contains(id, keyword) {
			results = append(results, task)
		}
	}
	return results
}

func (s *MemoryStore) GetAllTasks() []*model.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	results := make([]*model.Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		results = append(results, task)
	}
	return results
}

func (s *MemoryStore) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.tasks = make(map[string]*model.Task)
	s.executedTimes = make([]time.Duration, 0)
	s.totalSubmitted = 0
	s.pending = 0
	s.executed = 0
	s.cancelled = 0
}

func (s *MemoryStore) Uptime() time.Duration {
	return time.Since(s.createdAt)
}

func (s *MemoryStore) TotalTasks() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.tasks)
}

func (s *MemoryStore) GetExecutedTimes() []time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]time.Duration, len(s.executedTimes))
	copy(result, s.executedTimes)
	return result
}

func contains(s, substr string) bool {
	return len(substr) == 0 || indexOf(s, substr) >= 0
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
