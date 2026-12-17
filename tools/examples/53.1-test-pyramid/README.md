# 53.1 测试金字塔 · 配套示例

对应节：[53.1 测试金字塔](../../../v2/L5-工程效能/53-测试与质量保障/53.1-测试金字塔.md)

两层演示：

- **原理版** `principle/main.go`：给定「覆盖 100 条检查」，把同样的检查按金字塔（70 单元 / 25 集成 / 5 E2E）和倒金字塔（5 / 25 / 70）两种分配，算出各自的总耗时与「一次全绿概率」。纯标准库，20–40 行，手算表与输出逐项对拍。
- **生产版** `production/`：一个真实 Go 模块 + 分阶段 CI（`ci.sh`），用 build tag 把单元 / 集成 / 端到端三层拆开，先快后慢、失败即停。带一条真实故障注入路径（把打折逻辑改坏，看哪一层、多久抓住）。

## 版本钉死

- Go `1.24.5`（远程 `golang:1.24.5-alpine`，digest `sha256:daae04ebad0c21149979cd8e9db38f565ecefd8547cf4a591240dc1972cf1399`）
- Docker `29.10.2`（远程 Ubuntu 24.04.1）
- 本机交叉验证：Go `1.27.1` darwin/arm64

## 跑法

### 原理版

```bash
# 本机
go run principle/main.go

# 远程 Docker（优先）
docker run --rm -v "$PWD/principle":/src -w /src golang:1.24.5-alpine go run main.go
```

### 生产版

```bash
cd production
sh ci.sh           # 三层全跑：单元 → 集成 → 端到端
sh ci.sh unit      # 只跑单元层（本地快速自检）
```

远程 Docker：

```bash
docker run --rm -v "$PWD/production":/src -w /src golang:1.24.5-alpine sh ci.sh
```

## 真实输出

见 `raw/`：

- `principle.txt` — 原理版输出（本机 + 远程 Docker 逐字一致）
- `ci-allgreen.txt` — 生产版三层全绿的分阶段耗时
- `ci-unit-only.txt` — 只跑单元层
- `ci-fault-unit.txt` — 故障注入：打折逻辑改坏后单元层立刻失败（失败即停，后两层没跑）

## 浮动说明

- 生产版 `ci.sh` 打印的毫秒耗时是墙钟实测，随机器和机器负载会让它浮动几毫秒到几十毫秒；判断只看量级（单元 < 集成 < 端到端）与「失败即停」的顺序，不看具体数字。
- 原理版输出是纯计算（固定输入、无随机），三端逐字一致，可精确对拍。

## 清理

所有验证容器都带 `--rm`；远程只在 `/root/luban531-20261216/` 下写入，未删除远程任何既有内容。
