# 76.0 概论：四把尺子（账平、结算、差错、守成）

对应 [76 概论](../../../v2/L4-组件与技术/76-金融核心架构/0-概论.md)。

| 文件 | 作用 |
|---|---|
| `main.go` | 原理版：只用 Go 标准库，把 76.1–76.5 五节的四组数字算一遍（试算平衡、多边轧差、差错判定、限额并发 / RTO / RPO / 审计链） |
| `production/schema.sql` | 生产版表结构：科目、账户、凭证（业务单号唯一）、分录、借贷平衡延迟约束触发器、试算平衡与总分核对视图、限额表 |
| `production/seed.sql` | 与原理版同一组科目、账户、期初与 5 张平衡凭证 |
| `production/verify.sh` | 在 Docker 里起 `postgres:16-alpine`，跑通「5 张凭证入库 → 三条失败路径 → 10 个并发限额扣减」，跑完删容器 |

## 跑法

原理版（在 `tools/examples/76-fin-models/` 下）：

```bash
go run ./76.0
```

生产版（有 Docker 的 Linux 机器或 Docker Desktop）：

```bash
bash 76.0/production/verify.sh
```

## 真实输出

- `raw-76.0-principle.txt`：原理版完整回显（go1.27.1，`go vet` 零提示）。
- `raw-76.0-prod.txt`：生产版完整回显（Ubuntu 24.04.1，Docker 29.10.2，PostgreSQL 16.16）。

## 浮动说明

所有数字都是写死的整数与定点小数，输出不随机器变化（本次未取系统时间、未测耗时）。