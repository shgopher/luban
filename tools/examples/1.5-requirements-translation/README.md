# 1.5-requirements-translation：需求到技术翻译的两层演示

[1.5 需求到技术的翻译](../../../v2/需求/1-需求工程/1.5-需求到技术的翻译.md) 的配套代码。原理版用固定输入演示「模糊词 / 分位缺负载」两种判定；生产版是评审前的翻译门禁，读 CSV 清单，给真实退出码并可选写决策记录。两层只用 Go 标准库。

## 环境

- 本机：Go 1.27.1 / darwin-arm64，Docker 29.9.2
- 远程原生：Ubuntu 24.04.1（内核 6.8.0-48）/ Go 1.24.5 linux-amd64
- 远程 Docker：29.10.2 / 镜像 `golang:1.24-alpine`（Go 1.24.13）

按「远程优先 → 远程 Docker 优先」执行；远程用公钥 BatchMode 连接，只创建 `/root/luban15-20261216/`，容器 `--rm`，未删远程任何既有内容，口令未使用、未落盘。原始回显在 `raw/`。

## 原理版：翻译前后各检查四条

```bash
cd principle && GO111MODULE=off go run main.go
```

翻译前 4 条里命中 1 条模糊词无数字、1 条分位缺负载，退出码 1；翻译后 4 条全过，退出码 0。本机、远程原生、远程 Docker 三端逐字一致（远程两份 sha256 `7b056e10d7e99b8e373734df16396231d5f469992bb3ee7efb5cf872a11e61ae`；本地只多一行 `RC=0` 回显标记）。完整输出见 `raw/local-principle.txt`、`raw/remote-native-principle.txt`、`raw/remote-docker-principle.txt`。

## 生产版：CSV 清单门禁

```bash
cd prod && GO111MODULE=off CGO_ENABLED=0 go build -o gate .
for f in requirements.csv requirements-fuzzy.csv requirements-noload.csv requirements-hardfail.csv requirements-openfail.csv; do
  ./gate -file "$f"; echo "EXIT=$?"
done
```

真实退出码：

| 场景 | 清单 | 退出码 |
|---|---|---|
| 五条齐全（2 指标 + 1 硬边界 + 2 待定） | `requirements.csv` | 0 |
| 模糊词没有数字兜底 | `requirements-fuzzy.csv` | 2 |
| 有分位却没有负载前提 | `requirements-noload.csv` | 3 |
| 硬边界没有 owner | `requirements-hardfail.csv` | 4 |
| 待定项没有 owner / 截止日 | `requirements-openfail.csv` | 5 |

清单汇总行「条目=5 指标=2 硬边界=1 待定=2 不可判定=0 缺负载=0 无主=0」来自真实回显。本机 Go1.27.1、远程原生 Go1.24.5 与远程 Docker `golang:1.24-alpine` 三组输出逐字一致，sha256 `2c5cd366c6c228b8b3f55295a8a48b975b77dbf79c420a337b5fd78f471c8f7c`，见 `raw/local-prod.txt`、`raw/remote-native-prod.txt`、`raw/remote-docker-prod.txt`。

## 可退与复现细节

- 默认只诊断（模式=观察），不写任何文件；确认后加 `-apply` 才写 `review-decision.md`，写坏就退回版本控制里的上一版。
- `go run` 会把子程序退出码统一包成 1；要看真实的 2/3/4/5/0，必须先 `go build` 成二进制再跑。
- 容器里没有 go.mod，`go build` 要带 `GO111MODULE=off`。
- 清单里的日期与人数是示例假设，不是线上采集数据；换掉 CSV 里的值重跑，结论随之变化。
