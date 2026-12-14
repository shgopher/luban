# 27.5 单体内部的演进 · 可跑示例

对应章节：[27.5 单体内部的演进](../../../v2/L2-架构风格/27-单体与模块化/27.5-单体内部的演进.md)。

## 跑什么

- **原理版**（`main.go`）：只读一个「谁 import 谁」的文本夹具，算四个退出指标：跨模块 `internal` 违规数、模块级循环依赖数、最高扇入、改动一个包的影响模块数。
- **生产版**（`production/cmd/gate/main.go`）：吃真实 `go list -e` 的输出，按 `rules*.json` 判阶段闸门；退出码 `0` 通过、`1` 门禁未过、`2` 配置或输入错误。

## 本机跑法（Go 1.21+）

```bash
cd tools/examples/27.5-evolution-gates
go run . fixtures/before.txt user.internal
go run . fixtures/after.txt user.internal
cd production
(cd before && go list -e -f '{{.ImportPath}} {{join .Imports " "}}' ./... > ../deps-before.txt)
(cd after  && go list -e -f '{{.ImportPath}} {{join .Imports " "}}' ./... > ../deps-after.txt)
go build -o /tmp/luban275-gate ./cmd/gate
/tmp/luban275-gate -deps deps-before.txt -rules rules-before.json
/tmp/luban275-gate -deps deps-after.txt  -rules rules-after.json
/tmp/luban275-gate -deps deps-before.txt -rules rules-before-frozen.json
/tmp/luban275-gate -deps deps-before.txt -rules rules-before.json -dry-run
```

真实回显见 `raw/local.txt`。本机环境：Go 1.27.1 darwin/arm64。

## 远程 Linux 复跑

```bash
scp -r . root@<server>:/tmp/luban275-remote-<stamp>
ssh root@<server> 'cd /tmp/luban275-remote-<stamp>/production && ...'
```

真实回显见 `raw/remote.txt`。远程环境：Ubuntu 24.04.1 / Linux 6.8.0-48-generic x86_64 / Go 1.24.5。两端四个指标与全部退出码逐字一致。

## 关键读数

| 指标 | 演进前 | 阶段②完成后 |
|---|---|---|
| 跨模块 internal 违规 | 1 | 0 |
| 模块级循环依赖 | 1 | 0 |
| 最高扇入 | 2 (`user/internal`) | 1 (`payment/api`) |
| 改动 `user/internal` 的影响模块数 | 3 (`order,payment,user`) | 2 (`order,user`) |

## 失败路径与可退

- 真实循环依赖下，不加 `-e` 的 `go list` 报 `import cycle not allowed`、`rc=1`；加 `-e` 才能拿到完整依赖图给检查器判。
- `rules-bad.json` 是截断的 JSON：`rc=2`，报 `unexpected end of JSON input`。
- 不存在的 `-deps` 文件：`rc=2`，报 `no such file or directory`。
- `-dry-run` 只报告不阻断，用于观察与回滚演练；`rules-before-frozen.json` 把存量的两条违规写进白名单并把影响面基线冻结在 `3`，只允许“只减不增”，不是永久豁免。

## 浮动说明

- 指标数由夹具和真实包图决定；换工程后要重跑并记录新的基线，不能照抄这里的 `1 / 1 / 2 / 3`。
- `go list` 的版本差异只影响输出格式，不影响这里的字段；两端 Go 1.27.1 与 1.24.5 实测一致。
- 远程目录是每次新建的 `/tmp/luban275-remote-<时间戳>`，没有删除任何既有对象。
