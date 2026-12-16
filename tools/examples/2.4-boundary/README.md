# 2.4-boundary：业务模型到系统边界的两层演示

[2.4 从业务模型到系统边界](../../../v2/需求/2-业务与领域建模/2.4-从业务模型到系统边界.md) 的配套代码。原稿的 Python `coupling.py` 已按「Go 优先」改为 Go：原理版算跨边界比例，生产版做边界决策门禁。全部仅用标准库。

## 环境

- 本机：Go 1.27.1 / darwin-arm64
- 远程原生：Ubuntu 24.04.1（内核 6.8.0-48）/ Go 1.24.5 linux-amd64
- 远程 Docker：29.10.2 / 镜像 `golang:1.24-alpine`（Go 1.24.13）

远程通过公钥 BatchMode 连接，只创建 `/root/luban24-20261216/`，容器全部 `--rm`，未删远程任何既有内容；口令未使用、未落盘。

## 原理版：跨边界比例

```bash
cd principle && GO111MODULE=off go run main.go
```

三端（本机 Go 1.27.1、远程原生 Go 1.24.5、远程 `golang:1.24-alpine`）逐字一致，输出正文 sha1 `4f27e2e6b524597081a4af0d73b60a95c746ef69`：

```text
能力总数=9 已映射活动=7 未映射能力=2
流程流转=5 跨边界流转=4 跨边界比例=80% 判定=需重组(阈值60%)
边界间调用对：
  订单中心→库存中心
  库存中心→履约中心
  风控中心→履约中心
  履约中心→财务中心
最忙边界：履约中心 被3条流转碰到
```

## 生产版：边界决策门禁

```bash
cd prod && GO111MODULE=off CGO_ENABLED=0 go build -o gate .
./gate -config boundary.json -observe   # 只诊断，不写文件
```

`boundary.json` 里的频次（下单用券 12 万次/日等）是业务量估算假设，不是线上采集数据；改参数重跑即可看到结论随假设变。真实退出码：

| 场景 | 配置 | 退出码 |
|---|---|---|
| 五问全过 + observe | `boundary.json` | 0 |
| 硬约束（解释权）答否 | `boundary-hardfail.json` | 4 |
| 阈值越界 1.6 | `boundary-badthreshold.json` | 2 |
| 配置文件不存在 | `nope.json` | 3 |
| 写 ADR（不加 `-observe`） | `boundary.json` | 0 |

完整回显（原生 + Docker 逐字一致）见 `raw/remote-full.txt` 与 `raw/remote-docker-fixed.txt`；本机原理版见 `raw/local-principle.txt`。

## 复现细节

- `go run` 会把子程序退出码统一包成 1；要看真实的 4/2/3/0，必须先 `CGO_ENABLED=0 go build -o gate .` 编成二进制再跑。
- Docker 里 `go build .` 同样需要 `GO111MODULE=off`（目录无 go.mod）。
- `-observe` 是可退开关：只输出诊断，不写 `boundary-decision.md`。
