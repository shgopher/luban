# 29.5 通用语言 · 可运行示例

对应正文：[29.5 通用语言](../../../v2/L2-架构风格/29-领域建模与边界/29.5-通用语言.md)。

两层演示都只用 Go 标准库，没有外部依赖。原理版证明「别名 → 规范术语」的匹配机制；生产版把它接到真实文件、按上下文分作用域的配置和 CI 退出码上。

## 跑法

```sh
# 原理版：内存里的一段样本代码
GO111MODULE=off go run principle/main.go

# 生产版：扫真实 .go 文件；命中即退出码 1
go run ./production -dir production/fixture -config production/terms.json

# 误报对照：把财务文件也按交易上下文的规则扫
go run ./production -dir production/fixture -config production/terms.json -scope internal/trade

# 灰度 / 回滚：只报告不拦截（退出码 0）
go run ./production -dir production/fixture -config production/terms.json -dry-run

# CI 脚本：STRICT=1 拦截，STRICT=0 只报告
STRICT=1 sh ci.sh
```

前置：Go 1.21+（仓库用 Go 1.24.5 / 1.27.1 实测）。不需要数据库、Redis 或网络。`production/fixture/` 是故意保留别名的巡检样本，**不参与编译**，所以可以直接 `go run ./production`；要扫描自己的仓库，把 `-dir` 换成本地路径，`-config` 换成按上下文写好作用域的 JSON。

## 真实回显

| 文件 | 环境 | 复现什么 |
|---|---|---|
| `raw/principle-local.txt`、`raw/principle-linux.txt` | macOS 15 / Go 1.27.1、Ubuntu 24.04.1 / Go 1.24.5 | 同一个 9 行片段：10 个违规名字 / 17 次 / 3 个概念 |
| `raw/production-scope-local.txt`、`raw/production-scope-linux.txt` | 同上 | 生产版扫两个上下文的真实文件：命中相同 10/17/3，退出码 1 |
| `raw/production-forced-*.txt` | 同上 | 强制单一规则：财务的 `AccountID` 被误伤，11/20/3，说明禁用词表必须按上下文维护 |
| `raw/production-dryrun-*.txt`、`raw/ci-strict0-local.txt`、`raw/ci-strict1-local.txt` | 同上 | `-dry-run` 与 `STRICT=0` 仍报 10/17/3，但退出码 0；`STRICT=1` 退出码 1 |
| `raw/production-badconfig-*.txt`、`raw/production-baddir-*.txt` | 同上 | 配置缺失、目录不存在 → stderr 报错、退出码 2，不会静默放行 |
| `raw/linux-env.txt` | 远程 Linux | 编译器与系统版本 |

远程实验目录：`/root/luban295-review-20261213`（只创建、写入，未删除任何远程对象）。

## 浮动说明

- 数字由固定样本与固定配置决定，重跑应逐字一致；换样本或改 `terms.json` 后总数会变。
- 正则扫描读的是文本，注释和字符串里的英文词也会命中；换 `go/ast` 可消除这类误报，正文已写这个边界。
- `go run` 在非零退出时会额外打印 `exit status 1`；`raw/` 里的生产版回显用 `go build` 后的二进制采集，去掉了这行噪声，退出码仍是 1。
