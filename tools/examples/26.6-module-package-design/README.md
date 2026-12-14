# 26.6 模块化与包设计 · 示例区

对应节：[26.6 模块化与包设计](../../../v2/L2-架构风格/26-分层与依赖/26.6-模块化与包设计.md)。

两层演示用同一组数字：原理版从 `deps.tsv` 算 Ca/Ce/I/A/D；生产版从真实 Go module 的 `go list -e -json ./...` 读 import 图并跑规则。两层都只用 Go 标准库，不依赖任何第三方包。

| 层 | 目录 | 真实依赖 | 跑法 |
|---|---|---|---|
| 原理版 | `principle/` | 真实 TSV 文件 + Go 标准库（不用内存 map） | `cd principle && go vet ./... && go run .` |
| 生产版 | `production/` + `fixtures/` | 两个真实 Go module（8 个非标准包）+ 规则 JSON | `sh run.sh`（本机）或 `sh remote-run.sh`（远程） |

## 原理版

```bash
cd principle
go vet ./...
go run .
```

真实回显：`raw/production-raw.txt` 的 `### principle` 段与 `raw/production-remote-raw.txt` 同名段，两端七行逐字一致。`infra/config` 的 D=1.00 与 `util` 的 D=0.75 来自同一份 `deps.tsv`，可手算复核：`util` 的 `I=1/(1+3)=0.25`、`A=0/(0+12)=0.00`、`D=|0+0.25-1|=0.75`。

## 生产版

前置：本机 Go 1.21+（实测 1.27.1 darwin/arm64）；远程 Go 1.24.5 linux/amd64。远程需要已有 SSH 公钥，脚本用 `BatchMode`，不使用密码。

```bash
# 本机：先 build 再跑，才能看到二进制的真实退出码（go run 会包装成 1）
sh run.sh > raw/production-raw.txt 2>&1

# 远程：只新建临时目录，不删除任何远程对象
sh remote-run.sh
```

真实回显：`raw/production-raw.txt`、`raw/production-remote-raw.txt`。九块读数逐块一致：

1. strict 检查违规夹具：2 处违规（`adapter-isolation`、`domain-pure`），rc=1。
2. dry-run：同样 2 处，`DRY-RUN` 前缀，rc=0。
3. 带 `-baseline`：两处都进基线豁免，rc=0；去掉 `-baseline` 即回到第 1 条，这就是可退。
4. 修复夹具 strict：0 处违规，rc=0（扫描 8 个非标准包）。
5. 规则文件不存在：rc=2。
6. 真实 import 环：`go build ./...` 报 `import cycle not allowed`，rc=1；同一模块交给 gate 也报 `[no-cycle]`，rc=1。
7. 跨模块 import `internal`：`use of internal package ... not allowed`，rc=1。
8. 同一模块把包移到 `pkg/public` 下，外部 `go run ./pkgmain` 打印 `public-ok`，rc=0。
9. 一个目录放两个 package：`found packages a (a.go) and b (b.go)`，rc=1。

唯一的环境差异：第 5 块与第 9 块的绝对路径本机是示例区绝对路径、远程是 `/root/luban266-XXXXXX/...`；`go version` 行也随环境变。其余关键读数逐字一致。

## 浮动说明

- `deps.tsv` 的第一行是注释，程序按制表符分列；末列为空表示没有内部依赖。
- `rules.json` 钉死两条规则；`baseline.json` 只豁免当前两处已知违规，修复夹具不需要它。
- 远程只新建了 `/root/luban266-XXXXXX/` 并写入文件（最后一次为 `/root/luban266-iDsIts/`），**未删除任何远程对象**；用户提供的密码未使用、未落盘。
