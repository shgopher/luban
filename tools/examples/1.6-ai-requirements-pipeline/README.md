# 1.6 AI 辅助需求流水线：示例区

对应正文：[1.6 AI 辅助需求流水线](../../v2/需求/1-需求工程/1.6-AI辅助需求流水线.md)。

两道程序把「先问、分层写、执行留痕」变成可跑的门禁：

- `principle/main.go`：原理版，纯标准库、固定账本，回答「六道闸怎么算」。
- `prod/main.go`：生产版，读真实 Markdown 文件，回答「上生产怎么拦、怎么退」。

## 跑法

```sh
cd principle && GO111MODULE=off go run main.go
cd ../prod && GO111MODULE=off go build -o gate && ./gate -dir fixtures/ok
```

生产版失败路径（先 `go build -o gate main.go`，不要用 `go run`，否则子程序退出码会被包成 1）：

```sh
./gate -dir fixtures/bad-prd       # exit 2
./gate -dir fixtures/bad-design    # exit 3
./gate -dir fixtures/bad-spec      # exit 4
./gate -dir fixtures/bad-plan      # exit 6
./gate -dir fixtures/bad-evidence  # exit 7
./gate -dir fixtures/bad-note      # exit 7
./gate -dir fixtures/missing       # exit 8
```

写入与回滚：

```sh
./gate -dir fixtures/ok -apply      # 写 decision.md，保留 decision.bak
./gate -dir fixtures/ok -rollback   # 从 decision.bak 恢复
```

## 真实回显

- `raw/remote-native.txt`：远程 Ubuntu 24.04.1 / Go 1.24.5 原生。
- `raw/remote-docker.txt`：远程 Docker 29.10.2 / `golang:1.24-alpine` 编译 + `alpine:3.20` 运行（`--rm`、`--network none`）。
- `raw/local-native.txt`：本机 Go 1.27.1 交叉验证。

三端口径一致：合法 `6/6`、删被放弃方案 `5/6`；退出码 0/2/3/4/6/7/8；`apply` 与 `rollback` 后 `decision.md` 的 sha256 都是 `c79af2650c0141c314bac0db730310a868be7d609eadd17773c82e005af4c549`。

源码 sha1：原理版 `a55a9bebc95c1c2a0313f5c82af264eff03c53bf`，生产版 `45a7f39d8fae124b935b4e73a63b4f2c22e7fb89`。

## 浮动说明

- `sha256` 对夹具全文取摘要；改动任一 `.md` 都会变，正文里的值只对当前夹具成立。
- 退出码是程序逻辑，不随机器变；`PRD 31 行`、`200 行代码`、`6.45 倍`是文中示例约定，不是实测产能数据。
- 远程只用公钥登录；口令未使用、未落盘。只建 `/root/luban16-20261216/`，容器一律 `--rm`，未删远程既有内容。
