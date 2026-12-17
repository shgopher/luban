# 53 章概论示例区：把「测多深、测得住」算成六行

对应节：[第 53 章 测试与质量保障 · 概论](../../../../v2/L5-工程效能/53-测试与质量保障/0-概论.md)

## 这套示例证明什么

概论是判断 / 地图类章节，按写作法 1.3 **原理与落地是同一段实现，故不拆两层**：六行输出既是「每把尺子吃什么变量」的原理演示，也是评审时对齐口径的工具。真实组件、配置与失败路径在 53.1–53.10 各节，这里不重复。

`main.go` 只用 Go 标准库，不联网、不读系统时间、不用随机数；`go run main.go` 即可跑。六行依次对应六个概念：

1. **分层**：1000 单元 × 0.01s + 100 集成 × 1s + 10 E2E × 60s = 710s；全写成 E2E 是 66600s，约 94 倍。
2. **flaky**：单条 0.1% × 500 条 → 39.4% 至少红一次；降到 0.01% → 4.9%。
3. **替身**：重构多一次无害 Get，mock 绿=false（绑定调用次数），fake 绿=true（只看行为）。
4. **覆盖率**：cov=35.7，门槛 50 → FAIL(exit1)、门槛 30 → PASS(exit0)、漏报 → MISS(exit1)。
5. **回归**：新失败 → BLOCK(exit1)、仍失败 → 放行(exit0)、已修复 → 放行(exit0)。
6. **契约**：can-i-deploy=false → exit1，改坏字段的生产者不许上线。

## 跑法

前置：Go 1.20+（只用到 `fmt`、`math`）。

```bash
cd tools/examples/53-overview
go run main.go
# 六行输出，见 raw/local.txt
```

无工具链的机器可用静态二进制 + `alpine:3.20`（容器 `--rm`，跑完即退）：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o overview-static main.go
docker run --rm --network none -v "$(pwd)":/w -w /w alpine:3.20 ./overview-static
```

## 真实输出索引（raw/）

| 文件 | 内容 |
|---|---|
| `local.txt` | 本机 macOS / Go 1.27.1 `go run` 六行 |
| `remote-native.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 `go run` 六行 |
| `remote-docker.txt` | 远程 Docker 29.10.2 / `alpine:3.20` 跑静态二进制六行 |
| `local-docker.txt` | 本地 Docker 29.9.2 / `alpine:3.20` 跑静态二进制六行 |

四份六行输出逐字一致，sha1 都是 `a3c1db400b0d0462ddade926fbcbc1f7e42ed30a`。

## 版本与环境

- 本机：macOS / Go 1.27.1。
- 远程服务器：Ubuntu 24.04.1，内核 6.8.0-48，Go 1.24.5，Docker 29.10.2。
- 远程 Docker：`alpine:3.20`，`docker run --rm --network none`，只挂载本次新建的 `/root/luban530-20261216/`。
- 本地 Docker：29.9.2，`alpine:3.20`。
- 验证只创建远程 `/root/luban530-20261216/`；未删除远程既有容器、镜像、网络、目录或数据；SSH 用免密 BatchMode，口令未写入任何文件。

## 浮动说明

六行都是**冻结输入下的教学算例**，不是任何生产团队的监控值：分层数量与单次耗时、单条 flaky 概率、覆盖率 35.7、can-i-deploy=false 都是写死在 `main.go` 里的假设，目的是让读者改一个变量就看见结论怎么翻。方向不随数值改变；具体数按你的仓库、流量和工具版本重算。`math.Pow` 在四端给出同样的四舍五入结果，故 39.4% / 4.9% 逐字一致。
