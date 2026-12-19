#!/bin/bash
# 在 run.sh 退出后单独运行：证明 tmux server 托管着会话、tmux 看不到 agent 状态，
# 并跑四条真实失败路径与一条可退路径。
set -euo pipefail

SOCKET=luban64
DEMO=${DEMO_ROOT:-/tmp/agent-orchestration}
REPO="$DEMO/repo"

t() { tmux -L "$SOCKET" "$@"; }

echo
echo "== 版本 =="
tmux -V
git --version
bash --version | head -1
cat /etc/alpine-release 2>/dev/null || true

echo
echo "== 3. 创建脚本已退出：0 个客户端，3 个会话仍在"
clients=$(t list-clients -F '#{client_name}' 2>/dev/null | wc -l | tr -d ' ')
echo "attached clients: $clients"
t list-sessions -F '#{session_name} (#{session_windows} window)'

echo
echo "== 4. tmux 眼里只有 pane：看不到 working / blocked / idle"
t list-panes -a -F '#{session_name} | #{pane_current_path} | #{pane_current_command}'

echo
echo "== 5. 真实状态由 agent 自己报（这里用状态文件模拟）"
for f in "$DEMO"/status/*.status; do
  printf '%s: %s\n' "$(basename "$f" .status)" "$(cat "$f")"
done

echo
echo "== 6. 失败路径一：已被 worktree 检出的分支不能再检出一次"
git -C "$REPO" worktree add "$DEMO/wt-x" agent/a 2>&1 || true

echo
echo "== 7. 失败路径二：工作区有未提交文件，直接 remove 会被拒绝"
echo scratch > "$DEMO/wt-a/scratch.txt"
git -C "$REPO" worktree remove "$DEMO/wt-a" 2>&1 || true

echo
echo "== 8. 失败路径三：同名 tmux 会话不能再建"
t new-session -d -s agent-a 2>&1 || true

echo
echo "== 9. 失败路径四：两个 agent 写同一文件，后写的覆盖先写的"
echo "agent-a 的写入" > "$DEMO/shared.txt"
echo "agent-b 的写入" > "$DEMO/shared.txt"
echo "共享文件只剩：$(cat "$DEMO/shared.txt")"

echo
echo "== 10. 可退：remove --force 只删工作目录，分支仍在；再删分支"
git -C "$REPO" worktree remove --force "$DEMO/wt-a"
echo "worktree list after remove:"
git -C "$REPO" worktree list
echo "branches left:"
git -C "$REPO" branch --format='%(refname:short)'
git -C "$REPO" branch -D agent/a

echo
echo "结论：tmux 能保住终端，但 working 与 blocked 在 pane 里都只是 sleep；"
echo "     要显示 working/blocked/idle，得在 tmux 之上再包一层状态感知（herdr 那一类）。"

# 收尾：只清理这个 demo 的 socket 与目录
if [ "${KEEP:-0}" != "1" ]; then
  t kill-server 2>/dev/null || true
  for a in a b c; do
    git -C "$REPO" worktree remove --force "$DEMO/wt-$a" 2>/dev/null || true
  done
  rm -rf "$DEMO"
  echo
  echo "已清理（KEEP=1 可保留现场）"
fi