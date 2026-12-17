# 51.1 分支策略：可复跑证据

对应正文：[51.1 分支策略](../../../v2/L5-工程效能/51-版本与协作/51.1-分支策略.md)。

两层演示各自独立可跑，输入同源：都是「分支挂 D 天 → 合并冲突文件数」这张表。

## 环境（钉死）

| 端 | Go | git |
|---|---|---|
| 本机 macOS | go1.27.1 | 2.56.0 |
| 远程 Ubuntu 24.04.1 原生 | go1.24.5 | 2.43.0 |
| 远程 Docker `golang:1.24-alpine` + `apk add git` | go1.24.x | 2.52.1 |

`merge-tree --write-tree` 在 2.38+ 行为一致；三端输出逐字一致，差异只在 git 版本戳。

## 原理版：`principle/main.go`

返工成本模型：把冲突数表折成「每月返工机时」。15 分钟/冲突、5 分钟/rebase、504 PR/月都是可替换假设，不是实测值。

```bash
cd principle && GO111MODULE=off go run main.go
```

真实输出（`raw/principle-*.txt` 三端逐字一致，sha256 `7dcb13db…`）：

```
conflicts-by-age： 1d=0 2d=1 3d=1 5d=2 10d=2 20d=6
assumptions     ： 15 min/conflict + 5 min/rebase, 504 PR/month
trunk-based(<2d)   avg-age= 1.2d  rework/PR=   9min  PRs=504  ->   74 h/month
long-lived(~1w+)   avg-age= 8.2d  rework/PR=  39min  PRs=504  ->  326 h/month
gap = 252 person-hours/month (approx 1.5 FTE, 168h/month)
```

## 生产版：`production/main.go`

用真实 git 跑三件事，不是内存仿真：

1. **冲突随分叉宽度增长**：建 12 个文件的合成仓库，feature 改 6 个热点文件，主干按天提交到第 1/2/3/5/10/20 天打 tag；每个 tag 上用 `git merge-tree --write-tree <tag> feature` 数真实冲突文件数，退出码 1 = 有冲突。
2. **CI 冲突预判**：`merge-tree` 不碰工作区、不产生合并提交（`status --porcelain` 前后都为空）。
3. **可退**：真实 `git merge` 后 `git revert -m 1 HEAD`，HEAD 从 `457c15f` 到 `9444a36`——两条不同提交，历史保留两者。

```bash
cd production && GO111MODULE=off go run main.go
# 远程 Docker（golang:1.24-alpine 不带 git，需 apk add）：
# docker run --rm -v "$PWD/..:/w" -w /w/production golang:1.24-alpine \
#   sh -c "apk add --no-cache git >/dev/null 2>&1; GO111MODULE=off go run main.go"
```

真实输出（`raw/production-*.txt` 三端逐字一致，sha256 `9aa29c99…`）：

```
== experiment: merge feature into main@dayD via git merge-tree ==
dayD  main-hot-files  conflict-files  merge-tree-exit
   1   0              0              0
   2   1              1              1
   3   1              1              1
   5   2              2              1
  10   2              2              1
  20   6              6              1

== CI gate: merge-tree never touches worktree / never commits ==
merge-tree d20 feature -> exit=1, first-line(tree)=afd14aa0de2cb595dc457ff38c80c94f604903ca
worktree status before=[] after=[] (both empty => no side effect)

== rollback: merge (fast-forward-able, no conflict) then git revert ==
git merge feature -> exit=0, Merge made by the 'ort' strategy.
git revert -m 1 HEAD -> exit=0, [gate-demo 9444a36] Revert "merge feature for demo"
HEAD 457c15f -> 9444a36 (two different commits: history keeps both, rollback is a new commit)
```

注意：git 提交哈希由固定日期（`GIT_AUTHOR_DATE=2026-01-01T00:00:00+00:00`）保证三端一致；换仓库内容哈希会变，表中「冲突文件数」与退出码的形状不变。

## 分支命名钩子（远程 git 2.43.0 实证）

`raw/hook-remote-native.txt`：

```
=== A. good branch feature/order-split ===    exit=0
=== B. bad branch fix-测试 (hook on) ===      分支名不合格: fix-测试   exit=1
=== C. bad branch fix-测试 (--no-verify) ===  exit=0
```

钩子脚本用 `git config core.hooksPath githooks` 生效；`.git/hooks/` 不被 git 跟踪，新人克隆后要执行一次配置。`--no-verify` 是本地钩子的天然后门，所以要不可绕过得靠服务端规则 / CI 校验。

## 会漂的数

- 返工机时 74/326/252 依赖三个假设，换团队真实值结论形状不变、绝对值变。
- `merge-tree` 输出的 tree 哈希、`revert` 的提交哈希由输入内容与固定日期决定；改合成仓库会变。
- 冲突数 0/1/1/2/2/6 是这个 12 文件合成仓库的实测，不是任何生产仓库的统计。
