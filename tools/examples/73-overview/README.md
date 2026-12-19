# 73-overview：第 73 章概论「八笔账」复算

对应正文：[第 73 章 0-概论](../../../v2/L4-组件与技术/73-前端与客户端架构/0-概论.md) 的「八笔账」一节。

这个程序**不是**新的压测或浏览器实验，只做三件事：拿 73.1–73.8 各节已保存的实测输入，复算字节、倍率、公式与确定性算法，再用断言把结果和正文口径锁住。程序不联网、不启动浏览器、不启动 nginx 或 GraphQL 服务。

## 文件

- `main.go`：Go 标准库复算程序，八组输出对应正文八笔账。
- `precision.mjs`：JS `JSON.parse` 精度复验（对应 73.4 的 `9007199254740993`）。
- `raw/run-remote-2026-12-18.txt`：远程 Docker 里 Go 程序的原始输出（含 gofmt、go vet、run 与 `RUN_RC=0`）。
- `raw/precision-node-2026-12-18.txt`：远程 Docker 里 Node 22 精度复验输出。

## 本地跑法

```bash
cd tools/examples/73-overview
go run .
node precision.mjs
```

## 远程 Docker 复验（2026-12-18）

按「优先远程服务器 Docker、用完清理」的要求，在 `root@189.24.91.75`（Ubuntu 24.04.1 LTS x86_64，Docker 29.10.2）上执行：

```bash
docker run --rm --network none \
  -v /root/luban73-overview:/src -w /src \
  -e GO111MODULE=off golang:1.27.1-bookworm \
  sh -c "gofmt -w main.go && gofmt -l . && go vet main.go && go run main.go"

docker run --rm --network none \
  -v /root/luban73-overview:/src -w /src \
  node:22-bookworm sh -c "node -v; node precision.mjs"
```

结果：`gofmt -l .` 无输出、`go vet` 通过、Go 程序退出码 0、Node 输出 `parsed.id = 9007199254740992` 且 `parsed.id === 9007199254740993 ? true`。演示目录 `/root/luban73-overview` 已验证删除（`No such file or directory`），容器均为 `--rm`。

## 数字口径与漂移说明

- 输入是 73.1–73.8 当前稿的实测值（毫秒值来自各自实验环境：73.1 为 macOS/Chrome 157，73.2 为远程容器 Chromium 124，73.7 为远程 nginx/Chromium 组合）。
- 稳定口径是**字节、次数、倍率**；毫秒绝对值随机器与负载漂移，正文已标注环境。若各子节重测后数字变化，先更新对应子节与 `main.go` 输入，再同步正文；程序断言会阻止正文与程序口径不一致。
- 正文中 `[1]` 的 5.2 倍（5.16）、7%（7.3%）是对程序输出的四舍五入，程序标签里同时打印了两位小数。
- 73.8 当前稿 L19 仍引用旧的「同页 6 个请求串行 1,215 ms、并发 438 ms」说法，与 73.2 现稿的 2,775/1,501 ms 不一致；本概论与 `main.go` 统一采用 73.2 现稿数字，73.8 的遗留引用未在本任务中改动。
