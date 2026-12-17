# 51.6 AI 代码审查：示例区

对应正文：[51.6 AI 代码审查：分层过闸、证据分级、范围控制](../../v2/L5-工程效能/51-版本与协作/51.6-AI代码审查.md)。

两道程序把「从 diff 到证据」变成可跑的门禁：

- `principle/main.go`：原理版，纯标准库、五条 finding 写死，回答「一条 finding 怎么判成 blocker / 跟进 / 停 / 拒绝」。
- `prod/main.go`：生产版，读真实 git 仓库 + findings JSON，回答「上生产怎么验证据、怎么拦、怎么退」。

## 跑法

```sh
cd principle && GO111MODULE=off go run main.go
cd ../prod && bash run-scenes.sh /tmp/luban516
```

`run-scenes.sh` 幂等：`/tmp/luban516` 不存在时自动造一个固定 commit 的 git 仓库（提交者、日期写死，三端 commit hash 一致），已存在则复用。

生产版退出码（用脚本跑，别用 `go run`，否则子程序退出码会被包成 1）：

| 退出码 | 场景 | 触发 |
|---|---|---|
| 0 | ok / noloc | 无已实测 blocker、无越界、门禁全绿 |
| 3 | bad-format | gofmt -l 报出本次改动文件 |
| 4 | bad-test | `go test ./...` 失败 |
| 5 | blocker | 有已实测 blocker（blame 定位真实行 + 在本次 diff） |
| 6 | escalate | finding 要求改公共 API，停上报 |
| 7 | rollback | 从 REVIEW.md.bak 恢复上一版报告 |

写入与回滚：默认只观察（OBSERVE_ONLY），加 `-apply` 才写 `REVIEW.md` 并留 `.bak`，`-rollback` 从 `.bak` 恢复（退出码 7 表示回滚动作完成）。

## 真实回显

- `raw/remote-native.txt`：远程 Ubuntu 24.04.1 / Go 1.24.5 / git 2.43.0 原生。
- `raw/remote-docker.txt`：远程 Docker 29.10.2 / `golang:1.24-bookworm`（Go 1.24.13 / git 2.39.5）`--rm --network none`，挂载同一源码目录重跑。
- `raw/local-native.txt`：本机 Go 1.27.1 交叉验证。

三端的原理版输出与生产版八条退出码序列逐字一致：

```
合计 BLOCKER=1 跟进=1 停上报=1 拒绝=0 建议=0
EXIT=0 EXIT=5 EXIT=6 EXIT=0 EXIT=3 EXIT=4 EXIT=0 EXIT=7
```

## 浮动说明

- commit 短 hash（`ba0e709` / `402bf33`）由写死的提交者、日期与文件内容决定；改任何一个都会变，正文只把它当「blame 能定位到真实 commit」的证据，不依赖具体值。
- `go test` 的耗时行会随缓存状态变化：第一次跑显示真实耗时（脚本已归一成 `<T>`），后续命中缓存显示 `(cached)`。两种都不影响判定，门禁只看退出码。
