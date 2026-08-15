#!/bin/bash
set -e

# ============================================
#  提交代码并推送到 GitHub 仓库（包含自身脚本）
# ============================================

# 1. 提示输入 session ID（用作提交信息）
read -p "请输入 session ID: " sessionId

# 2. 将自身脚本从暂存区排除
SELF="$(basename "$0")"
git add .
git reset -- "$SELF" 2>/dev/null || true

# 3. 提交
git commit -m "$sessionId"

# 4. 推送到远程仓库（已配置 origin 的情况下）
git push

# 5. 显示 commit ID（完整哈希）
echo
echo "最新 commit ID 如下："
git log --format=%H -1
