# 64.10-agent-orchestration：worktree 隔离 + tmux 会话托管

[64.10 多 Agent 编排](../../../v2/L4-组件与技术/64-机器学习系统/64.10-多Agent编排.md) 的配套示例，分原理版和生产版两层。

为什么生产版用 shell：它验证的是 tmux 会话与 git worktree 的进程/文件系统行为，不是算法；shell 是唯一能直接驱动两者的语言，判断逻辑只有一个 `case`，没有可测的复杂分支。原理版是 Go（只用标准库），与正文的 40 行代码一致。

## 目录

| 文件 | 作用 |
|---|---|
| `principle/main.go` | 原理版：40 行 Go，用 3 个 goroutine 模拟 3 个子 agent，验证「上下文隔离 + 共享任务记录」 |
| `run.sh` | 生产版：建一个仓库、3 个 worktree/分支、3 个 detached tmux 会话；每个会话的工作目录指向自己的 worktree |
| `agent.sh` | mock agent：先写状态文件（`working` / `blocked` / `idle`），再进入对应形态 |
| `verify.sh` | 在另一个进程里检查：会话是否仍存活、pane 里显示什么、真实状态在哪，跑四条失败路径与一条可退路径，最后清理 |
| `Dockerfile` | Alpine 3.20 + tmux + git + bash |
| `raw/` | 远程 Ubuntu Docker 实测的原始回显 |

## 原理版：40 行 Go

```bash
cd tools/examples/64.10-agent-orchestration
docker run --rm --network none -v "$PWD/principle":/work -w /work \
  golang:1.27.1-bookworm sh -c \
  'go version; gofmt -l .; GO111MODULE=off go vet main.go && echo go-vet-ok; GO111MODULE=off go run main.go'
```

实测输出（Go 1.27.1，`linux/amd64`；arm64 输出一致）：

```text
go version go1.27.1 linux/amd64
gofmt -l . 无输出
go-vet-ok
主会话收到 3 行:
a: 10 处 TODO
b: 8 处 TODO
c: 4 处 TODO
共享记录 task-record.log（按任务名排序后）:
claim a worker-1
claim b worker-2
claim c worker-3
done a worker-1 10
done b worker-2 8
done c worker-3 4
```

`task-record.log` 是运行产物，已在 `.gitignore` 之外，不入库；每次运行会重新生成。

## 生产版：git worktree + tmux

```bash
cd tools/examples/64.10-agent-orchestration
docker build -t luban-64.10-agent .
docker run --rm luban-64.10-agent
```

本机已装 tmux / git：

```bash
bash run.sh && bash verify.sh
```

- 用独立 socket `-L luban64`，不会碰你已有的 tmux 会话。
- `KEEP=1 bash verify.sh` 可保留现场；默认会清理 `/tmp/agent-orchestration` 和本 demo 的 tmux server。
- 依赖 `git`、`tmux`、`bash`。

### 实测环境与版本

- 主机：Ubuntu 24.04.1 LTS，内核 `6.8.0-48-generic`，`x86_64`，Docker 29.10.2。
- 容器：`alpine:3.20`（Alpine 3.20.10），`tmux 3.4`、`git 2.45.4`、`GNU bash 5.2.26(1)-release (x86_64-alpine-linux-musl)`。
- 原理版容器：`golang:1.27.1-bookworm`（`go1.27.1 linux/amd64`）。

### 完整输出（远程 Ubuntu Docker 实测，见 `raw/prod-remote.txt`）

```text
== 1. worktree 隔离：一 agent 一目录一分支
/tmp/agent-orchestration/repo  2a6b7d9 [main]
/tmp/agent-orchestration/wt-a  2a6b7d9 [agent/a]
/tmp/agent-orchestration/wt-b  2a6b7d9 [agent/b]
/tmp/agent-orchestration/wt-c  2a6b7d9 [agent/c]

== 2. tmux 会话：每个 agent 一个
agent-a (1 window)
agent-b (1 window)
agent-c (1 window)

== 版本 ==
tmux 3.4
git version 2.45.4
GNU bash, version 5.2.26(1)-release (x86_64-alpine-linux-musl)
3.20.10

== 3. 创建脚本已退出：0 个客户端，3 个会话仍在
attached clients: 0
agent-a (1 window)
agent-b (1 window)
agent-c (1 window)

== 4. tmux 眼里只有 pane：看不到 working / blocked / idle
agent-a | /tmp/agent-orchestration/wt-a | sleep
agent-b | /tmp/agent-orchestration/wt-b | sleep
agent-c | /tmp/agent-orchestration/wt-c | bash

== 5. 真实状态由 agent 自己报（这里用状态文件模拟）
wt-a: working
wt-b: blocked
wt-c: idle

== 6. 失败路径一：已被 worktree 检出的分支不能再检出一次
Preparing worktree (checking out 'agent/a')
fatal: 'agent/a' is already used by worktree at '/tmp/agent-orchestration/wt-a'

== 7. 失败路径二：工作区有未提交文件，直接 remove 会被拒绝
fatal: '/tmp/agent-orchestration/wt-a' contains modified or untracked files, use --force to delete it

== 8. 失败路径三：同名 tmux 会话不能再建
duplicate session: agent-a

== 9. 失败路径四：两个 agent 写同一文件，后写的覆盖先写的
共享文件只剩：agent-b 的写入

== 10. 可退：remove --force 只删工作目录，分支仍在；再删分支
worktree list after remove:
/tmp/agent-orchestration/repo  2a6b7d9 [main]
/tmp/agent-orchestration/wt-b  2a6b7d9 [agent/b]
/tmp/agent-orchestration/wt-c  2a6b7d9 [agent/c]
branches left:
agent/a
agent/b
agent/c
main
Deleted branch agent/a (was 2a6b7d9).

结论：tmux 能保住终端，但 working 与 blocked 在 pane 里都只是 sleep；
     要显示 working/blocked/idle，得在 tmux 之上再包一层状态感知（herdr 那一类）。

已清理（KEEP=1 可保留现场）
```

## 验到了什么

1. **worktree 隔离**：4 个目录、4 个分支，同一次运行里 commit 相同（本次 `2a6b7d9`），各自的暂存区互不影响。
2. **会话由 server 托管**：`run.sh` 退出后再查，`attached clients: 0` 且 3 个会话仍在——没有客户端，终端没死。
3. **tmux 的状态盲区**：`working` 与 `blocked` 两个 pane 的 `pane_current_command` 都是 `sleep`，从 pane 无法区分「在干活」还是「在等人」；`idle` 是 `bash`。
4. **状态得自己带**：状态文件里才有 `working` / `blocked` / `idle`，这正是 herdr 一类运行时在 tmux 之上补的那层。
5. **四条失败路径**：同分支被 worktree 占用、工作区有未提交文件时 remove 被拒、同名 tmux 会话重复、两个 agent 同目录写同一文件后写覆盖先写。
6. **可退**：`git worktree remove --force` 只删工作目录，分支仍在；`git branch -D agent/a` 再删分支；`tmux -L luban64 kill-server` 退出本 demo 的 server。

## 环境与浮动

- 路径固定为 `/tmp/agent-orchestration`；commit hash 每次不同（内容相同也会因时间戳变化），要比较的是同一次运行里 4 个目录相同。
- `pane_current_command` 依赖进程调度：采样瞬间可能显示 `bash` 或 `sleep`。**关键不是具体值，而是 `working` 与 `blocked` 无法区分**。
- 容器架构不同（amd64 / arm64）不影响脚本输出；原理版 Go 程序输出与架构无关。
- `verify.sh` 默认清理：杀 `luban64` 这个 socket 的 server、删 worktree 和 demo 目录。镜像不会自动删，需要时 `docker rmi luban-64.10-agent`。

## 不验证什么

- 真实 herdr / luvus 的 socket API、pane 状态感知：示例只是用状态文件模拟 agent 自报状态。
- 交互式 attach/detach 的键盘操作：验证的是「0 个客户端时会话仍存活」，不是快捷键。
- 真实 Codex / Claude Code 的登录与调用：正文里的 `codex exec` 示例未验证，缺 API key 与 CLI 安装；验证的是它下面这一层 worktree 隔离、tmux 会话托管、agent 状态自报。
- 多机、权限隔离、资源限制：这些属于容器/调度层，不在本节范围。