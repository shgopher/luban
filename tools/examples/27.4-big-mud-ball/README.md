# 27.4 大泥球的形成路径 · 可复跑示例

对应章节：[27.4 大泥球的形成路径](../../../v2/L2-架构风格/27-单体与模块化/27.4-大泥球的形成路径.md)。

## 前置与版本

- 本机：macOS / Go 1.27.1（darwin arm64）。
- 远程：Ubuntu 24.04 / Linux 6.8.0-48-generic x86_64 / Go 1.24.5。
- 只用 Go 标准库，没有外部依赖；`go.mod` 里 `go 1.21` 是下限，两端都能编译。

## 原理版：三行手写依赖表，手算对输出

```sh
cd tools/examples/27.4-big-mud-ball
go build -o checker .
./checker -deps fixtures/principle.deps          # 退出码 1：发现 1 环 + 1 处内部依赖
./checker -deps fixtures/principle.deps -dry-run # 退出码 0：只报告
```

`fixtures/principle.deps` 的每一行是「包路径 + 它 import 的包路径」，与 `go list -f` 的输出同格式。手算：环 `order -> payment -> order` 一条；`order` 从外部 import `user/internal/model` 一处；`common` 被 `payment`/`user`/`report` 三个包 import，扇入 3。真实回显见 `raw/local-principle.txt` 与 `raw/remote-all.txt`。

## 生产版：两个真实 Go module，先把环跑出来再修掉

`production/` 与 `production-fixed/` 是两个独立的真实 Go module（`example.com/shop`），不是内存仿真：

```sh
cd tools/examples/27.4-big-mud-ball
(cd production && go list -e -f '{{.ImportPath}} {{join .Imports " "}}' ./... > ../fixtures/before.deps)
./checker -deps fixtures/before.deps   # 环 1 / 内部依赖 1 / 最高扇入 common=2，退出码 1

(cd production-fixed && go list -e -f '{{.ImportPath}} {{join .Imports " "}}' ./... > ../fixtures/after.deps)
./checker -deps fixtures/after.deps    # 环 0 / 内部依赖 0 / 最高扇入 common=2，退出码 0
```

`go list` 必须加 `-e`：循环依赖的包在普通 `go list` 下会以退出码 1 拒绝列出，`-e` 才把「谁 import 了谁」原样吐出来，这正是体检要看的原始证据。

修复内容：`payment` 不再 import `order`；`order` 改为 import `user` 的公开包；`user/internal/model` 改由 `user` 自己 import。所有改动都在 `production-fixed/`，`production/` 保留原状供对比。真实回显见 `raw/local-production-before.txt`、`raw/local-production-after.txt`。

## 失败路径与可退

```sh
./checker -deps fixtures/nope.deps  # 缺文件：stderr 提示，退出码 2
./checker                           # 缺参数：stderr 提示，退出码 2
./checker -deps fixtures/before.deps -dry-run  # 只报告不判定：退出码 0
```

`-dry-run` 用于先看体检报告、不阻断 CI；把 CI 命令从 `./checker` 换成 `./checker -dry-run` 就是可退开关，恢复只需改回原命令。服务不做任何写操作，不需要回滚数据。

## 真实回显文件

| 文件 | 内容 |
|---|---|
| `raw/local-principle.txt` | 本机版本 / 编译 / 原理版两次运行 |
| `raw/local-production-before.txt` | 本机治理前 `go list` 与检查结果 |
| `raw/local-production-after.txt` | 本机治理后 `go list` 与检查结果 |
| `raw/local-failures.txt` | 本机两条失败路径 |
| `raw/remote-all.txt` | 远程 Linux 全部命令与回显 |

两端关键读数逐字一致：治理前 `1 条 / 1 处 / common = 2 / rc=1`，治理后 `0 条 / 0 处 / common = 2 / rc=0`，失败路径 `rc=2`。
