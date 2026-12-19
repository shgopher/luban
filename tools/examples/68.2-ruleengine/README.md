# 68.2-ruleengine：规则优先级与短路（原理版 + 生产版）

[68.2-规则引擎](../../../v2/L4-组件与技术/68-风控/68.2-规则引擎.md) 的配套代码。目录分两层：

```text
68.2-ruleengine/
├── principle/          # 原理版：40 行 Go，stdlib，无第三方依赖
├── production/         # 生产版：expr-lang/expr v1.18.2 + 快照/热更新/影子/回滚/决策日志
└── raw/                # 远程容器实跑的真实回显（含环境记录）
```

## 原理版

```bash
cd tools/examples/68.2-ruleengine/principle
go run .                # Go 1.27.1；只用标准库
```

真实输出（`raw/principle.txt`，远程 Docker `golang:1.27.1-bookworm`）：

```text
检查 R1 黑名单（优先级 10）
检查 R3 单笔超限（优先级 30）
命中 R3 单笔超限（优先级 30）→ reject，短路
```

规则故意按 R3、R1、R4 定义，运行时先按优先级排序再顺序匹配，命中即短路；请求金额 60000、新设备、非黑名单，R4 条件也成立，但被 R3 短路，所以不被检查。

## 生产版

```bash
cd tools/examples/68.2-ruleengine/production
go mod download         # 首次需要网络拉取 expr v1.18.2；国内可先 export GOPROXY=https://goproxy.cn,direct
sh run_demo.sh          # 启动本地 HTTP 服务（127.0.0.1:18082）并跑 7 个场景
```

- 依赖：`github.com/expr-lang/expr v1.18.2`（`go.mod` / `go.sum` 钉死哈希）。
- 实测环境：远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic x86_64）+ Docker 29.10.2 + 容器 `golang:1.27.1-bookworm`（sha256:8d48e12ec567…，容器内 `go1.27.1 linux/amd64`），记录见 `raw/env.txt`。
- 全部真实回显：`raw/prod-demo.txt`。覆盖：
  1. 正常决策（金额 60000、新设备，v1）→ 命中 R3，`reject`；
  2. 影子模式（v2 只记录不生效）→ 返回仍是 v1 的 `pass`，`shadow` 显示 v2 会判 `verify`（R4）；
  3. 热更新到 v2 → 同一请求从 `pass` 变 `verify`，`previous` 保留 v1；
  4. 失败路径一：`bad_v3.json` 表达式编译失败 → HTTP 400，整份拒绝，v2 继续生效；
  5. 失败路径二：请求缺 `amount` 字段 → 求值报错，按 `on_error: reject` fail-closed 拒绝，`hit_rule: "ERR"`；
  6. 可退：`POST /admin/rollback` 切回 v1，同请求恢复 `pass`；
  7. 决策日志 `decisions.jsonl`：每条带 `ruleset_version`、`action`、`hit_rule`、`features` 与影子对比。
- 清理（跑完删掉临时数据）：

```bash
rm -f decisions.jsonl server.log
# 容器内验证的，退出后容器随 docker run --rm 删除；本次验证用 docker rm -f <容器名> 并删除挂载目录
```

## 结构

- `production/rulesets/v1.json`：10 条规则，与基准测试同一组（R1 黑名单 … R10 模型高分）。
- `production/rulesets/v2.json`：只改 R4 阈值（10000 → 5000）。
- `production/rulesets/bad_v3.json`：R4 的 `when` 写坏（`amount >` 缺阈值），用于验证加载被整份拒绝。

## 说明

- 计时与时间戳会随机器和运行时刻变化，正文引用的是 `raw/` 里记录的那一次真实回显。
- 生产版是单实例内存快照 + 本地 JSONL 日志的教学实现；多实例统一分发、远程配置中心等边界见正文「生产版」末尾。