# 4.3 技术选型的评估维度：可复算的打分器

对应节：[4.3 技术选型的评估维度：先定尺子、先过否决、留好退路](../../../v2/需求/4-技术决策与ROI/4.3-技术选型的评估维度.md)

## 跑法

```bash
cd tools/examples/4.3-selection-score
go vet ./...
go run principle/main.go                       # 原理版：固定输入，30 行核心逻辑
go run . -weights weights.json -candidates candidates.json
go run . -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 10
```

生产版用二进制跑，才能看到程序自己的退出码（`go run` 会把非零退出码统一包装成 1）：

```bash
CGO_ENABLED=0 go build -o selector .
./selector -weights weights-bad.json -candidates candidates.json       # exit=1
./selector -weights weights.json -candidates candidates-tampered.json  # exit=2
./selector -weights weights.json -candidates candidates-no-evidence.json # exit=4
./selector -weights weights.json -candidates candidates.json -out adr.md
```

远程 Ubuntu（按「远程优先、远程 Docker 优先」执行）：

```bash
scp -r . root@<host>:/root/luban43-20261216/
ssh root@<host> 'sh /root/luban43-20261216/run-remote.sh'
ssh root@<host> 'sh /root/luban43-20261216/run-principle-remote.sh'
```

## 真实回显

| 文件 | 内容 |
|---|---|
| `raw/local-principle.txt` | 本机 Go 1.27.1 / darwin，原理版输出 |
| `raw/local-go1.27.txt` | 本机 Go 1.27.1，生产版 `go run` 全量（含两条失败路径） |
| `raw/remote-native.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 原生，生产版二进制全量 + ADR 内容 |
| `raw/remote-docker.txt` | 远程 Docker 29.10.2 / `golang:1.24-alpine`(Go 1.24.13) 容器内编译并运行，生产版全量 + ADR 内容 |
| `raw/remote-principle-native.txt` | 远程原生原理版 |
| `raw/remote-principle-docker.txt` | 远程 Docker 原理版 |
| `raw/remote-docker-no-evidence.txt` | 远程 Docker 证据缺失失败路径，真实退出码 4 |

原理版三端输出 10 行逐字一致，sha256 前缀 `e4b36a451b7aa045`（只取输出正文，不含命令行与版本行）。生产版三端的决策、分数、退出码逐字一致；`golang:1.24-alpine` 与本机 Go 版本不同，只影响编译器版本行。

## 数据与边界

- Kafka / RocketMQ / RabbitMQ 的分值是**演示假设**，用来展示算法和评审顺序，不是产品评测排名；每条分数在 `candidates.json` 里都有 `evidence` 字段，真实评审必须换成可核对的事实。
- 权重锁是 `weights.json` 文件的 sha256：`3277a1d78976dbd3c7d6027e3f6f48cb10f7f8c5cee942aa15de260cad4ff746`。打分文件记录这个值；改权重后哈希对不上，程序退出 2。
- 平手带 10% 是评审前约定的噪声阈值，不是数学常数；本例 `3.5 ÷ 86.0 = 4.1%`，落在带内。
- 敏感度只挪两个权重，且总分始终 100；挪 5 点不翻转，挪 10 点首名翻转，说明结论对权重敏感。
- 没有真实云账单、真实压测数据与真实事故统计，文中不给出这些数字；`exit_condition` 里的 P99 300 毫秒只是示例门槛。

## 可退与清理

- 不写 `-out` 即 dry-run，程序不落盘；`adr-native.md` / `adr-docker.md` 都是本次新建文件。
- 远程只创建 `/root/luban43-20261216/`、编译产物与拉取的 `golang:1.24-alpine` 镜像；容器全部 `--rm`，未删远程任何既有内容。
- 如需清理本次实验，先列清单并确认，再执行：

```bash
docker rmi golang:1.24-alpine
rm -rf /root/luban43-20261216
```
