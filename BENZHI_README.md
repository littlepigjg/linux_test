# 轻量级延迟任务调度器 (Delay Task Scheduler)

一个基于 Go 标准库的轻量级延迟任务调度服务，提供 HTTP API 提交、查询、取消延迟任务，并支持统计接口和优雅关闭。

## 技术栈

- **语言**: Go 1.21
- **依赖**: 仅使用 Go 标准库
- **端口**: 8080

## 项目结构

```
cmd/server/main.go              # 入口
internal/
  config/config.go               # 配置
  model/task.go                  # 数据模型
  store/memory_store.go          # 内存存储（含 2 个运行时缺陷）
  scheduler/scheduler.go         # 后台扫描调度器
  handler/task_handler.go        # 任务 API 处理器
  handler/stats_handler.go       # 统计 API 处理器
  server/server.go               # HTTP 服务器
pkg/
  logger/logger.go               # 日志
  response/response.go           # 响应封装
```

## API 端点

| 方法 | 路径 | 描述 |
|------|------|------|
| POST | `/task` | 提交延迟任务 |
| GET | `/task/{id}` | 查询任务状态 |
| DELETE | `/task/{id}` | 取消任务 |
| GET | `/stats` | 获取统计信息 |
| GET | `/health` | 健康检查 |
| GET | `/ready` | 就绪检查 |

## 标准构建命令

```bash
# 编译
go build ./...

# 运行
go run ./cmd/server

# 测试
go test ./...

# 静态检查
go vet ./...
```

## 标准运行命令

```bash
# 直接运行
go run ./cmd/server

# 编译后运行
go build -o server ./cmd/server && ./server
```

## Docker 构建

```bash
# 使用评测脚本构建
./build_benzhi_docker.sh

# 手动构建
docker build -f benzhi.Dockerfile -t delay-scheduler:latest .

# 运行容器
docker run -p 8080:8080 delay-scheduler:latest
```

## 已植入缺陷

| bug_id | 位置 | 描述 |
|--------|------|------|
| `delay-concur-001` | `internal/store/memory_store.go` | 并发 map 读写，高并发下 panic |
| `delay-slice-001` | `internal/store/memory_store.go` | 切片索引越界，访问空切片 [9] |