# 58.8-archjudge：核心系统伤害值

[58.8 架构优劣的判据](../../../v2/L5-工程效能/58-架构治理/58.8-架构优劣的判据.md) 的配套代码。
公式：`伤害值 = Σ 每一处 log₂(该处修改行数 + 1)`，一处修改 = `git diff -U0` 里的一个 hunk（以 `@@` 开头的一段）。

## 原理版：40 行 Go 复算四个补丁

```bash
cd tools/examples/58.8-archjudge
go run ./principle
```

输出（Go 1.27.1）：

```text
f1 处数=2 修改行=2 伤害值=2.00
f2 处数=2 修改行=4 伤害值=3.00
f3 处数=1 修改行=15 伤害值=4.00
f4 处数=6 修改行=10 伤害值=7.58
```

`testdata/f1.patch … f4.patch` 是从一个最小订单核心（`Validate` + `Total`，34 行含空行）的四个提交里导出的 `git diff -U0 -- core`，所以不依赖那个仓库的 `.git` 也能复现正文的四行结果。

## 生产版：Git 2.39.5 的 pre-receive 钩子接住每次推送

在 Docker 里跑（固定 `golang:1.27.1-bookworm`，容器内 Go 1.27.1 + Git 2.39.5）：

```bash
# 1. 建真实仓库并对 4 个提交逐个数（与原理版同一组改动）
docker run --rm -v "$PWD":/work -w /work golang:1.27.1-bookworm sh production/run.sh

# 2. 三条失败路径：混提交 / 纯注释提交 / 把逻辑挪到周边绕过路径过滤
docker run --rm -v "$PWD":/work -w /work golang:1.27.1-bookworm sh production/failures.sh

# 3. 可退：warn 只打印；block 拒绝超阈值推送；改回 warn 或移走钩子即恢复
docker run --rm -v "$PWD":/work -w /work golang:1.27.1-bookworm sh production/rollback.sh
```

三个脚本都会在容器里的 `/tmp` 建临时仓库，容器退出即消失。真实回显保存在 `production/raw/`：

| 文件 | 内容 |
|---|---|
| `raw/environment.txt` | Ubuntu 24.04.1 LTS · Docker 29.10.2 · Go 1.27.1 · Git 2.39.5 |
| `raw/principle.txt` | 原理版四行输出 + `gofmt -l .` 无输出 |
| `raw/production-run.txt` | 4 个真实提交的伤害值与原理版逐项一致 |
| `raw/production-failures.txt` | 1.58 vs 1.00+1.00 / 纯注释 2.81 / 绕过过滤 1.00 |
| `raw/production-rollback.txt` | warn 放行 → block 拒绝 → 改回 warn 放行 → 移走钩子停用 |

目录：

```text
58.8-archjudge/
├── principle/main.go              # 原理版：读 testdata 补丁算伤害值（40 行）
├── testdata/f1.patch … f4.patch   # 四个功能提交的 -U0 补丁
└── production/
    ├── main.go                    # 计分器：对真实 Git 仓库的 old..new 算分
    ├── hook/pre-receive           # 服务端钩子：按提交逐个算，warn 或 block
    ├── base/core/order.go         # 34 行最小订单核心（初始提交）
    ├── seed-repo.sh               # 建裸仓库 + 4 个功能提交（git apply --unidiff-zero）
    ├── run.sh / failures.sh / rollback.sh
    └── raw/                       # 远程真实输出
```

注意：`testdata/*.patch` 是 `-U0` 补丁，没有上下文行；用 `git apply` 应用时要加 `--unidiff-zero`（`seed-repo.sh` 里已经加了）。