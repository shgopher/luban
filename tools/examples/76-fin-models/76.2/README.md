# 76.2 交易与清结算：两层示例

对应正文：[76.2 交易与清结算](../../../../v2/L4-组件与技术/76-金融核心架构/76.2-交易与清结算.md)。

| 目录 / 文件 | 对应层 | 跑法 | 真实输出 |
|---|---|---|---|
| `principle/main.go` | 原理版：40 行算多边净额与头寸检查 | 在 `principle/` 下 `go run main.go` | [`raw-76.2-principle.txt`](../raw-76.2-principle.txt) |
| `prod/` | 生产版：PostgreSQL 16 + Go，T 日清算、T+1 结算、幂等重跑、头寸不足、回滚 |
| `main.go` | 对照程序：同时输出逐笔全额、双边轧差、多边净额、头寸与时间线 | `go run ./76.2` | [`raw-76.2.txt`](../raw-76.2.txt) |

## 生产版怎么跑

前置：本机有 Docker；会拉取 `postgres:16-alpine` 与 `golang:1.27.1-bookworm`。

```bash
cd tools/examples/76-fin-models/76.2/prod
bash run.sh
```

脚本会创建一个临时 Docker 网络和 PostgreSQL 容器（挂载 `schema.sql` 建表并写入初始头寸），编译 `app`，按 `demo.sh` 跑完 7 步演示，结束后删除容器和网络。完整输出见 [`raw-76.2-prod.txt`](../raw-76.2-prod.txt)。

## 关键约束

- `txns.id` 主键：同一交易号重复提交只记一次。
- `settlement_instructions.instruction_no` 主键：结算指令号唯一，防重复划拨。
- `clearing_entries(batch_no, member)` 联合主键：同一批次同一成员只有一条净额。
- `institutions.position_cents CHECK (position_cents >= 0)`：头寸不能扣成负数。