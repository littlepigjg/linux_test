# Bug 复现说明

本项目包含 **2 个故意设计的运行时缺陷**，用于测试开发者的 Bug 定位和修复能力。

---

## Bug 1：并发读写缺陷（concurrent map read/write）

### 位置
`internal/store/memory_store.go`
- `GetTask()` 方法（第 58-66 行）
- `CancelTask()` 方法（第 68-84 行）

### 问题描述
`GetTask()` 和 `CancelTask()` 方法在读取 map 时未加锁（没有使用 `s.mu.RLock()` / `s.mu.Lock()`），而后台的 `scheduler` 协程会定时调用 `ExecuteTask()` 修改 map（该方法正确使用了写锁）。当多个 goroutine 并发读写同一个 map 时，会触发 **fatal error: concurrent map read and map write** 导致 panic。

### 触发条件
服务启动后，同时执行以下操作：
1. 后台 scheduler 扫描协程定时（每 1 秒）调用 `GetPendingTasks()` 和 `ExecuteTask()` 修改 map
2. HTTP 请求并发调用 `GET /task/{id}`（触发 `GetTask()` 无锁读）
3. HTTP 请求并发调用 `DELETE /task/{id}`（触发 `CancelTask()` 无锁读+写）

### 复现步骤
```bash
# 1. 启动服务
go run ./cmd/server &

# 2. 快速创建多个任务（模拟并发）
for i in $(seq 1 20); do
  curl -s -X POST http://localhost:8080/task \
    -H "Content-Type: application/json" \
    -d "{\"id\": \"bug-test-$i\", \"delay_sec\": 5}" &
done

# 3. 在任务等待期间，持续查询和取消（与后台扫描并发）
for i in $(seq 1 20); do
  curl -s http://localhost:8080/task/bug-test-$i &
  curl -s -X DELETE http://localhost:8080/task/bug-test-$i &
done
wait

# 4. 高并发下大概率触发 panic
```

### 预期错误信息
```
fatal error: concurrent map read and map write

goroutine 17 [running]:
...
/internal/store.(*MemoryStore).GetTask(...)
/internal/handler.(*TaskHandler).GetTask(...)
```

### 修复方向
在 `GetTask()` 中添加 `s.mu.RLock()` / `s.mu.RUnlock()`，在 `CancelTask()` 中添加 `s.mu.Lock()` / `s.mu.Unlock()`。

---

## Bug 2：切片越界缺陷（slice index out of range）

### 位置
`internal/store/memory_store.go` - `GetStats()` 方法（第 169-202 行）

### 问题描述
`GetStats()` 方法在 `executedTimes` 切片长度 < 10 时，进入 `else` 分支。该分支虽然用 `for` 循环遍历已有元素计算了 `totalMs`，但随后又强制访问 `s.executedTimes[9]`（固定索引 9）来凑够 10 个元素的平均值。当已执行任务数不足 10 个时，访问索引 9 会触发 **index out of range** panic。

### 触发条件
服务刚启动、已执行的任务数量 < 10 时，调用 `GET /stats` 接口。

### 复现步骤
```bash
# 1. 启动服务（重置状态）
go run ./cmd/server &

# 2. 只创建少量任务（< 10 个），设置短延迟
for i in $(seq 1 5); do
  curl -s -X POST http://localhost:8080/task \
    -H "Content-Type: application/json" \
    -d "{\"id\": \"short-$i\", \"delay_sec\": 1}"
done

# 3. 等待任务执行完成（约 2 秒）
sleep 3

# 4. 调用 /stats 触发 panic（此时 executedTimes 只有 5 个元素）
curl -s http://localhost:8080/stats
```

### 预期错误信息
```
panic: runtime error: index out of range [9] with length 5

goroutine 17 [running]:
/internal/store.(*MemoryStore).GetStats(...)
/internal/handler.(*StatsHandler).HandleGetStats(...)
```

### 修复方向
`else` 分支应检查切片实际长度，用实际元素数量计算平均值，而不是硬编码访问索引 9 和除以 10。