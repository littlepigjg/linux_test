package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"delay-scheduler/internal/model"
	"delay-scheduler/internal/store"
	"delay-scheduler/pkg/logger"
)

type Scheduler struct {
	store        *store.MemoryStore
	config       *model.SchedulerConfig
	logger       *logger.Logger
	mu           sync.Mutex
	running      bool
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	taskQueue    chan *model.Task
	workerCount  int
	executedCount int64
	errorCount   int64
}

func NewScheduler(st *store.MemoryStore, cfg *model.SchedulerConfig, log *logger.Logger) *Scheduler {
	if cfg == nil {
		cfg = model.DefaultSchedulerConfig()
	}
	return &Scheduler{
		store:     st,
		config:    cfg,
		logger:    log,
		taskQueue: make(chan *model.Task, cfg.QueueSize),
	}
}

func (s *Scheduler) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return fmt.Errorf("scheduler is already running")
	}

	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.running = true

	s.logger.Info("Starting scheduler with scan interval: %v, max workers: %d",
		s.config.ScanInterval, s.config.MaxWorkers)

	s.wg.Add(1)
	go s.scanLoop()

	for i := 0; i < s.config.MaxWorkers; i++ {
		s.wg.Add(1)
		go s.worker(i)
		s.workerCount++
	}

	s.logger.Info("Scheduler started successfully with %d workers", s.workerCount)
	return nil
}

func (s *Scheduler) Stop(timeout time.Duration) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return fmt.Errorf("scheduler is not running")
	}
	s.running = false
	s.mu.Unlock()

	s.logger.Info("Stopping scheduler with timeout: %v", timeout)

	s.cancel()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		s.logger.Info("Scheduler stopped gracefully")
		return nil
	case <-time.After(timeout):
		s.logger.Warn("Scheduler stop timed out after %v", timeout)
		return fmt.Errorf("scheduler stop timed out after %v", timeout)
	}
}

func (s *Scheduler) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Scheduler) scanLoop() {
	defer s.wg.Done()
	s.logger.Debug("Scan loop started")

	ticker := time.NewTicker(s.config.ScanInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			s.logger.Debug("Scan loop context cancelled, exiting")
			return
		case <-ticker.C:
			s.scanOnce()
		}
	}
}

func (s *Scheduler) scanOnce() {
	s.logger.Debug("Starting scan round")
	pendingTasks := s.store.GetPendingTasks()

	readyCount := 0
	for _, task := range pendingTasks {
		if task.ReadyToExecute() {
			select {
			case s.taskQueue <- task:
				readyCount++
			default:
				s.logger.Warn("Task queue full, dropping task: %s", task.ID)
			}
		}
	}

	if readyCount > 0 {
		s.logger.Debug("Found %d ready tasks in this scan round", readyCount)
	}
}

func (s *Scheduler) worker(id int) {
	defer s.wg.Done()
	s.logger.Debug("Worker %d started", id)

	for {
		select {
		case <-s.ctx.Done():
			s.logger.Debug("Worker %d context cancelled, draining remaining tasks", id)
			s.drainTasks()
			return
		case task, ok := <-s.taskQueue:
			if !ok {
				s.logger.Debug("Worker %d task queue closed, exiting", id)
				return
			}
			s.executeTask(task, id)
		}
	}
}

func (s *Scheduler) drainTasks() {
	for {
		select {
		case task := <-s.taskQueue:
			s.executeTask(task, -1)
		default:
			return
		}
	}
}

func (s *Scheduler) executeTask(task *model.Task, workerID int) {
	s.logger.Debug("Worker %d executing task: %s (delay_sec=%d)", workerID, task.ID, task.DelaySec)

	execStart := time.Now()

	// BUG: 使用不加锁的直接执行方法，与 GetTask/CancelTask 的读操作冲突
	err := s.store.ExecuteTaskDirect(task.ID)
	if err != nil {
		s.logger.Error("Failed to execute task %s: %v", task.ID, err)
		s.errorCount++
		return
	}

	s.simulatedExecution(task)

	actualDuration := time.Since(execStart)
	s.executedCount++

	s.logger.Info("Task executed: id=%s, delay_sec=%d, actual_duration=%v",
		task.ID, task.DelaySec, actualDuration)
}

func (s *Scheduler) simulatedExecution(task *model.Task) {
	s.logger.Debug("Simulating execution for task: %s", task.ID)
	time.Sleep(10 * time.Millisecond)
}

func (s *Scheduler) GetWorkerCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workerCount
}

func (s *Scheduler) GetExecutedCount() int64 {
	return s.executedCount
}

func (s *Scheduler) GetErrorCount() int64 {
	return s.errorCount
}

func (s *Scheduler) GetQueueSize() int {
	return len(s.taskQueue)
}

func (s *Scheduler) GetConfig() *model.SchedulerConfig {
	return s.config
}

func (s *Scheduler) UpdateScanInterval(interval time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if interval > 0 {
		s.config.ScanInterval = interval
		s.logger.Info("Scan interval updated to: %v", interval)
	}
}

func (s *Scheduler) RescheduleTask(id string, newDelaySec int) error {
	if newDelaySec < 0 {
		return fmt.Errorf("delay must be non-negative")
	}

	task, err := s.store.GetTask(id)
	if err != nil {
		return err
	}

	task.ScheduledAt = time.Now().Add(time.Duration(newDelaySec) * time.Second)
	s.logger.Info("Task %s rescheduled to %v", id, task.ScheduledAt)
	return nil
}

func (s *Scheduler) GetSchedulerStatus() map[string]interface{} {
	return map[string]interface{}{
		"running":        s.IsRunning(),
		"worker_count":   s.GetWorkerCount(),
		"executed_count": s.GetExecutedCount(),
		"error_count":    s.GetErrorCount(),
		"queue_size":     s.GetQueueSize(),
		"scan_interval":  s.config.ScanInterval.String(),
	}
}

func (s *Scheduler) GracefulDrain(timeout time.Duration) error {
	s.logger.Info("Draining scheduler tasks with timeout: %v", timeout)

	deadline := time.Now().Add(timeout)
	for len(s.taskQueue) > 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}

	remaining := len(s.taskQueue)
	if remaining > 0 {
		s.logger.Warn("Timeout reached, %d tasks remaining in queue", remaining)
		return fmt.Errorf("timeout reached with %d remaining tasks", remaining)
	}

	s.logger.Info("All tasks drained successfully")
	return nil
}
