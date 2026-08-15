package store

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"delay-scheduler/internal/model"
)

// TestConcurrentMapReadWrite 测试并发 map 读写缺陷
// 此测试在没有 -race 时可能会 panic，在有 -race 时会报告 data race
func TestConcurrentMapReadWrite(t *testing.T) {
	s := NewMemoryStore()

	// 添加一些任务
	for i := 0; i < 100; i++ {
		task := &model.Task{
			ID:          fmt.Sprintf("task-%d", i),
			DelaySec:    3600, // 1 hour delay
			Status:      model.StatusPending,
			ScheduledAt: time.Now().Add(time.Hour),
			CreatedAt:   time.Now(),
		}
		s.tasks[task.ID] = task
	}

	var wg sync.WaitGroup
	done := make(chan struct{})

	// 并发读协程 - GetTask 不加锁读取 map
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
					s.GetTask(fmt.Sprintf("task-%d", id))
				}
			}
		}(i)
	}

	// 并发写协程 - CancelTask 不加锁删除 map 条目
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
					s.CancelTask(fmt.Sprintf("task-%d", id))
				}
			}
		}(i)
	}

	// 并发写协程 - ExecuteTaskDirect 不加锁删除 map 条目
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
					s.ExecuteTaskDirect(fmt.Sprintf("task-%d", id))
				}
			}
		}(i)
	}

	// 运行一段时间后停止
	time.Sleep(2 * time.Second)
	close(done)
	wg.Wait()

	t.Log("并发测试完成")
}

// TestSliceIndexOutOfBounds 测试切片索引越界缺陷
func TestSliceIndexOutOfBounds(t *testing.T) {
	s := NewMemoryStore()

	// 初始状态 executedTimes 为空
	if len(s.executedTimes) != 0 {
		t.Errorf("期望 executedTimes 为空，实际长度为 %d", len(s.executedTimes))
	}

	// 调用 GetStats - 当 executedTimes 长度 < 10 时会触发 panic
	_, err := s.GetStats()
	if err != nil {
		t.Logf("GetStats 返回错误（预期行为，修复前会 panic）: %v", err)
	}
}