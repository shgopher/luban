# 75.5 逆向与异常：示例说明

对应正文：[75.5 逆向与异常](../../../../v2/L4-组件与技术/75-供应链与物流架构/75.5-逆向与异常.md)

## 目录

- `main.go`：原理版，40 行 Go（只用标准库），算 10,000 单、8% 退货率下「全部回中心仓 A」与「按原因分级 B」两种策略的逆向成本、回收价值、净损失与平均处理天数。固定随机种子 2026。
- `claims/main.go`：异常件赔付小算例（丢件 10、破损 20、超时 20，合计 4,700 元，占正向运费 5.9%）。
- `production/`：PostgreSQL 16 生产版（退货处置、幂等退款、质检改判冲正、赔付规则版本化与对账），跑法和说明见 `production/README.md`。

## 跑法（在 `75-scm-models` 模块根目录执行）

```bash
# 原理版与异常赔付（本机有 Go 1.24+ 即可；或使用文中钉死摘要的 Docker 镜像）
go run ./75.5
go run ./75.5/claims

# 生产版（需要 Docker；脚本自动起停一次性 PostgreSQL 16 容器）
bash 75.5/production/verify.sh
```

或在远程/本机 Docker 中运行原理版：

```bash
docker run --rm -v "$PWD":/src -w /src \
  golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 \
  go run ./75.5
```

## 真实输出

完整原始回显见上一层 `raw-75.5.txt` 与 `production/raw/`。原理版结果：

```text
无理由 357 件  尺码不符 158 件  质量问题 151 件  运输破损 91 件  其他 43 件
A：成本 13600 回收 32400（40.5%）净损失 61200 5.0 天
B：成本 5637 回收 41355（51.7%）净损失 44282 3.0 天
B 比 A 少损失 16918 元（28%），缩短 2.0 天
```

## 验证记录（2026-12-18）

- 远程 Ubuntu（1 核）Docker：`golang@sha256:8d48e12e…`（go1.27.1 linux/amd64）跑通 `main.go` 与 `claims/main.go`，输出与正文一致。
- 远程 Ubuntu Docker：`postgres@sha256:74da1b01…`（PostgreSQL 16.16，x86_64-pc-linux-musl）执行 `production/verify.sh`，退出码 0，原始回显存于 `production/raw/00–05*.txt`；本机 Docker（PostgreSQL 16.16，aarch64）结果一致（仅版本行架构不同）。
- 运行后容器已由脚本 `trap cleanup` 自动删除。
