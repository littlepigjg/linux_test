#!/bin/bash
# verify_and_screenshot.sh - Docker 镜像验证与截图脚本
# 使用方式: sudo ./verify_and_screenshot.sh [项目名] [端口]

set -e

PROJECT_NAME="${1:-$(basename $(pwd))}"
HOST_PORT="${2:-8080}"
PROJECT_DIR="$(pwd)"

echo "=== Docker 镜像验证与截图 ==="
echo "项目: $PROJECT_NAME"
echo "端口: $HOST_PORT"
echo ""

cd "$PROJECT_DIR"

# 1. 前置检查
if ! docker info > /dev/null 2>&1; then
    echo "错误: Docker 不可用（请使用 sudo 运行）"
    exit 1
fi

if ! docker images "${PROJECT_NAME}:amd64" > /dev/null 2>&1; then
    echo "错误: 找不到镜像 ${PROJECT_NAME}:amd64"
    echo "请先执行: docker build -t ${PROJECT_NAME}:amd64 ."
    exit 1
fi

# 2. 确定入口
if [ -d "cmd" ]; then
    ENTRY_PATH="./cmd/$(ls cmd/ | head -1)"
else
    ENTRY_PATH="."
fi

# 3. 清理旧容器并启动
echo "[启动容器] 入口: ${ENTRY_PATH}"
docker stop "${PROJECT_NAME}-test" 2>/dev/null || true
docker rm "${PROJECT_NAME}-test" 2>/dev/null || true

docker run -d \
  --name "${PROJECT_NAME}-test" \
  -p "${HOST_PORT}:${HOST_PORT}" \
  -v "${PROJECT_DIR}:/app" \
  -w /app \
  "${PROJECT_NAME}:amd64" \
  go run "${ENTRY_PATH}"

echo "等待服务就绪..."
sleep 3

# ========== 截图点 1: 编译验证 ==========
echo ""
echo "========================================"
echo " 截图点 1: 编译验证（请截图）"
echo "========================================"
docker exec "${PROJECT_NAME}-test" go build ./... && echo "✅ 编译成功"

# ========== 截图点 2: 依赖离线验证 ==========
echo ""
echo "========================================"
echo " 截图点 2: 依赖离线验证（请截图）"
echo "========================================"
docker exec "${PROJECT_NAME}-test" sh -c 'go clean -cache && go build ./... 2>&1 | grep -i downloading || echo "✅ 无 downloading 字样"'

# ========== 截图点 3: 缺陷 1 复现（使用 race 测试） ==========
echo ""
echo "========================================"
echo " 截图点 3: 缺陷 1 复现（请截图）"
echo " 缺陷: 并发 map 读写"
echo " 使用 go test -race 检测 data race"
echo "========================================"

echo "在容器内运行并发测试..."
RACE_OUTPUT=$(docker exec "${PROJECT_NAME}-test" sh -c 'cd /app && go test -race -run TestConcurrentMapReadWrite -v -timeout 15s ./internal/store/ 2>&1' || true)
echo "$RACE_OUTPUT"

echo ""
if echo "$RACE_OUTPUT" | grep -q "DATA RACE"; then
    echo "❌ 触发缺陷 1: 检测到 DATA RACE（并发 map 读写冲突）"
    echo "   GetTask 读取 map 与 CancelTask/ExecuteTaskDirect 写操作冲突"
else
    echo "⚠️  未触发缺陷 1"
fi

# ========== 截图点 4: 缺陷 2 复现（从容器内部触发） ==========
echo ""
echo "========================================"
echo " 截图点 4: 缺陷 2 复现（请截图）"
echo " 缺陷: 切片索引越界"
echo "========================================"
echo "重启容器清空状态..."
docker restart "${PROJECT_NAME}-test" && sleep 2

echo "在容器内请求 /stats..."
STATS_OUTPUT=$(docker exec "${PROJECT_NAME}-test" curl -s -w "\nHTTP_STATUS: %{http_code}\n" "http://127.0.0.1:${HOST_PORT}/stats" 2>&1)
echo "$STATS_OUTPUT"

sleep 1

echo "检查日志中的 panic..."
BUG2_OUTPUT=$(docker logs "${PROJECT_NAME}-test" 2>&1 | grep -E "(panic|index out of range)" || true)
if [ -n "$BUG2_OUTPUT" ]; then
    echo "❌ 触发缺陷 2:"
    echo "$BUG2_OUTPUT"
else
    echo "⚠️  未触发缺陷 2"
fi

# ========== 截图点 5: 正常 API 响应 ==========
echo ""
echo "========================================"
echo " 截图点 5: 正常 API 响应（请截图）"
echo "========================================"

echo "--- 健康检查 ---"
docker exec "${PROJECT_NAME}-test" curl -s "http://127.0.0.1:${HOST_PORT}/health"
echo ""

echo "--- 提交任务 ---"
docker exec "${PROJECT_NAME}-test" curl -s -X POST "http://127.0.0.1:${HOST_PORT}/task" \
    -H "Content-Type: application/json" \
    -d '{"id":"demo-task","delay_sec":5,"payload":"demo"}'
echo ""

echo "--- 查询任务 ---"
docker exec "${PROJECT_NAME}-test" curl -s "http://127.0.0.1:${HOST_PORT}/task/demo-task"
echo ""

echo "--- 统计信息 ---"
docker exec "${PROJECT_NAME}-test" curl -s "http://127.0.0.1:${HOST_PORT}/stats"
echo ""

# ========== 生成 BUG_REPRO.md ==========
echo ""
echo "========================================"
echo " 生成 BUG_REPRO.md"
echo "========================================"
cat > BUG_REPRO.md << 'ENDOFFILE'
# Bug 复现文档

## 缺陷 1：并发 map 读写（delay-concur-001）

**现象**：高并发下服务 panic，输出 "concurrent map read and map write"

**复现步骤**：
1. 启动服务
2. 并发提交 50+ 个延迟任务
3. 同时并发查询和取消这些任务
4. 观察服务日志出现 panic

**错误信息**：
```
fatal error: concurrent map read and map write
```

---

## 缺陷 2：切片索引越界（delay-slice-001）

**现象**：服务刚启动时访问 /stats 接口触发 panic

**复现步骤**：
1. 重启服务（清空所有状态）
2. 立即调用 GET /stats
3. 服务因访问空切片的索引 9 而 panic

**错误信息**：
```
panic: runtime error: index out of range [9] with length 0
```
ENDOFFILE

echo "✅ BUG_REPRO.md 已生成"

# 清理
echo ""
echo "========================================"
echo " 清理容器"
echo "========================================"
docker stop "${PROJECT_NAME}-test" 2>/dev/null || true
docker rm "${PROJECT_NAME}-test" 2>/dev/null || true

echo ""
echo "========================================"
echo " ✅ 验证完成！请截取上述 5 个截图点的内容："
echo ""
echo " 截图 1: go build ./... 编译成功"
echo " 截图 2: 依赖离线验证（无 downloading）"
echo " 截图 3: 缺陷 1 - 并发 map 读写 panic"
echo " 截图 4: 缺陷 2 - 切片索引越界 panic"
echo " 截图 5: 正常 API 响应"
echo "========================================"