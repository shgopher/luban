# 27.3 模块边界与依赖规则 · 可复跑示例

对应节：[27.3 模块边界与依赖规则](../../../v2/L2-架构风格/27-单体与模块化/27.3-模块边界与依赖规则.md)

本目录全部用 Go 标准库，不拉第三方依赖。两个夹具模块（`fixture/bad`、`fixture/good` 等）各自带 `go.mod`，模块名固定为 `example.com/app27`；规则检查器本身在仓库根 module 下。

## 跑法

在本目录执行：

```bash
go vet ./principle ./production
go run ./principle -root fixture/bad       # 原理版：坏图，1 处 internal + 1 个环 + 扇入 2
go run ./principle -root fixture/good      # 原理版：修好后 0 处
go build -o gate ./production              # 生产门禁，编译成二进制才能拿到真实的 exit 2
./gate -root fixture/bad -rules rules.json                       # rc=1，3 处新增违规
./gate -root fixture/bad -rules rules.json -dry-run              # rc=0，WOULD-FAIL
./gate -root fixture/bad -rules rules.json -baseline baseline.json # rc=0，3 处冻结，0 新增
./gate -root fixture/regression -rules rules.json -baseline baseline.json # rc=1，冻结后新增 1 处
./gate -root fixture/good -rules rules.json                      # rc=0，PASS
./gate -root fixture/good -rules nope.json                       # rc=2，缺配置
(cd fixture/bad && go build ./...)          # rc=1，import cycle not allowed
(cd fixture/internal-only && go build ./...) # rc=1，use of internal package not allowed
(cd fixture/good && go build ./...)         # rc=0
bash production/ci.sh fixture/good          # 两关都过，CI: PASS
bash production/ci.sh fixture/bad           # 第一关就红
```

完整回显见 [`raw/local-raw.txt`](raw/local-raw.txt) 与 [`raw/remote-raw.txt`](raw/remote-raw.txt)。

## 真实环境

- 本机：macOS / Go 1.27.1 / darwin-arm64。
- 远程：Ubuntu 24.04.1 / Linux 6.8.0-48-generic x86_64 / Go 1.24.5，临时目录 `/tmp/luban273-wYdQ4h`。用既有 SSH 公钥登录，用户提供的密码未使用、未落盘；远程只创建该临时目录和 `/tmp/luban273-gate` 二进制，未删除任何既有对象。
- 两端原理版与生产版输出除「缺少规则文件」那条的 stderr 刷新先后不同外逐字一致；两端 `go vet ./principle ./production` 均为 0。

## 数字对账

| 量 | 手算 | 原理版输出 | 生产版输出 |
|---|---|---|---|
| 跨模块 internal 违规 | order → user/internal，1 处 | `1 处 [order -> user/internal]` | `internal order/order.go:8` |
| 模块级环 | order → payment → order | `[order <-> payment]` | `cycle order <-> payment` |
| 扇入 | user/internal 被 order、user 依赖，2 | `user/internal=2` | `扇入最高: user/internal=2` |
| 共享表 | order 的 SQL 里出现 user_vip | 不在原理版检查范围 | `shared-table order/order.go:13` |

## 浮动说明

- Go 编译器的报错文案随版本可能有细微差异；正文引用的是 Go 1.27.1（本机）与 Go 1.24.5（远程）的实际回显。
- `go run` 会把子进程退出码包装成 1；要看真实的 `2`（缺配置 / 配置字段不全），先 `go build -o gate ./production` 再跑二进制。
- `baseline.json` 冻结的是「违规 ID」，ID 里带文件与行号；代码搬运导致行号变化时基线会失效，这正是要重新评审的信号，不是要静默放行。
