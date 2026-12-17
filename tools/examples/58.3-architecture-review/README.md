# 58.3 架构评审 · 示例区

对应正文：[58.3 架构评审](../../../v2/L5-工程效能/58-架构治理/58.3-架构评审.md)

## 目录

- `principle/main.go`：59 行 Go 原理版「评审就绪检查器」，只查材料齐不齐。
- `production/`：conftest v0.55.0 生产版 CI 门禁。
  - `good.yaml` / `weak.yaml` / `broken.yaml`：三份评审材料（合格、缺项、YAML 写坏）。
  - `policy/review.rego`：六条规则（5 条 deny + 1 条 warn）。
  - `policy-warn/review.rego`：可退用的降级策略（全部改 warn）。
  - `run.sh`：good 通过、weak 被拦。
  - `failures.sh`：三条失败路径（缺项 / YAML 解析失败 / 忘加 namespace 静默放行）。
  - `rollback.sh`：降级成告警与策略改坏后备份恢复。
- `raw/`：远程 Ubuntu 24.04.1 LTS + Docker 29.10.2 实跑原始回显。

## 跑法

### 原理版

```bash
cd principle
docker run --rm -v "$PWD":/app -w /app -e GO111MODULE=off golang:1.27.1-bookworm \
  sh -c 'go version; gofmt -l .; go run main.go'
```

预期：`gofmt -l .` 无输出；第一份材料 FAIL 0；第二份材料 3 FAIL + 1 WARN，退出码 1。

### 生产版

```bash
cd production
bash run.sh        # good 6 passed exit 0；weak 3 failures + 1 warning exit 1
bash failures.sh   # 三条失败路径
bash rollback.sh   # 降级与恢复
```

## 真实输出（raw/）

- `principle.txt`：Go 1.27.1，gofmt 无输出，FAIL 0 / FAIL 3，exit=1。
- `production-env.txt`：Ubuntu 24.04.1 LTS / Docker 29.10.2 / Conftest v0.55.0 / OPA 0.67.0。
- `production-run.txt`：good 6 passed exit 0；weak 2 passed / 1 warning / 3 failures exit 1。
- `production-failures.txt`：缺项 exit 1；YAML 写坏报错 exit 1；忘加 `--namespace review` 得 `0 tests` exit 0。
- `production-rollback.txt`：warn 不阻断 exit 0；加 `--fail-on-warn` exit 1；改坏策略 good 也挂 exit 1；备份恢复后 6 passed exit 0。