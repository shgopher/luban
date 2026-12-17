# 53.8 覆盖率与质量门禁 · 可复现实证

对应章节：[53.8 覆盖率与质量门禁](../../../../v2/L5-工程效能/53-测试与质量保障/53.8-覆盖率与质量门禁.md)。

## 跑法

远程环境：Ubuntu 24.04 / Docker 29.10.2 / 镜像 `golang:1.24-bookworm`（容器内 Go 1.24.13、git 2.39.5）。

```bash
# 把本目录拷到远程 /root/luban538-verify-20261216 后执行
sh run-remote.sh
```

脚本只用镜像里已有的 Go 和 git，不拉外部依赖；每次 `docker run --rm`，容器内 `/work` 是临时 git 仓库，远程目录只保留脚本与日志。

## 目录

- `principle/`：原理版。`discount.go` + 两个用例得到 70% 语句覆盖；`cmd/covergate/` 读 `cover.out`，按阈值退出 0/1；`extra/branch_test.go` 补上错误路径与批量折扣后达到 100%。
- `principle/mutation/`：把 `total*90/100` 换成 `total/100*90`，用 2000 与 1999 两个输入比较结果。
- `verify/`：生产版。`cmd/diffgate/` 读 `git diff -U0` 的新增行与 coverprofile 语句块求交，只卡新增代码；路径对不上时 fail closed；`-report-only` 只打印判定、退出 0。
- `run-remote.sh`：一键跑完环境、原理版、生产版、失败路径、可退、回滚。
- `raw/remote-final.log`：远程真实回显，正文引用的数字都出自这里。

## 真实输出摘要

- 原理版：`go test -coverprofile=cover.out .` 得 70.0%（7/10）；`go run ./cmd/covergate 80` 打印 `gate: FAIL (70.0% < 80%)`，退出码 1。补两个用例后 100.0%（10/10），`gate: PASS`。
- 变异体：`total=2000` 两者都是 1800（存活）；`total=1999` 原实现 1799、变异体 1710（被杀死）。
- 生产版：新增 `Rush` 分支未测时全仓 33.3%，新增代码 0/3，`gate: FAIL`，退出码 1；补测后全仓 100.0%，新增代码 3/3，`gate: PASS`。
- 失败路径：`-prefix wrong/` 让 diff 路径与 coverprofile 对不上，打印 `0 matched statements` 并退出 1；同一输入加 `-report-only` 打印相同判定但退出 0。
- 回滚：`git revert --no-edit HEAD` 撤销新增分支提交，日志留下 Revert 提交号。

## 会漂的数字

- 耗时（`0.005s` / `0.062s`）、git 提交哈希、容器 ID 每次都不同，正文不作为判据。
- 覆盖率百分比与 `x/y` 语句数固定：输入与阈值都写死在脚本里。
- Go/git 版本随镜像 tag 变化；正文把本次实测版本写明，不把小版本号当作恒定值。
