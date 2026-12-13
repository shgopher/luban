# 29.6 事件风暴工作坊 · 可运行示例

对应正文：[29.6 事件风暴工作坊](../../../v2/L2-架构风格/29-领域建模与边界/29.6-事件风暴工作坊.md)。

两层演示只用 Go 标准库。原理版在内存里数 5 张便利贴，手算 2/3 ≈ 0.67；生产版读真实 TSV 清单，按上下文输出体检结果，并有 dry-run 灰度与两类 format/open 失败路径。

## 跑法

```sh
# 原理版：20 多行，手算与输出对得上
go build -o bin/principle ./principle && ./bin/principle

# 生产版：strict 模式，有告警退出码 1
go build -o bin/health ./production && ./bin/health -wall production/wall.tsv

# 灰度：只报告，退出码 0
./bin/health -wall production/wall.tsv -dry-run

# CI：STRICT=1 拦截，STRICT=0 只报告
STRICT=1 BIN=./bin/health sh ci.sh
STRICT=0 BIN=./bin/health sh ci.sh

# 两条失败路径：文件不存在 / 列数不对，都是退出码 2
./bin/health -wall production/not-exist.tsv
./bin/health -wall production/bad-wall.tsv
```

前置：Go 1.21+（本机 Go 1.27.1 / macOS 15，远程 Go 1.24.5 / Ubuntu 24.04.1 实测）。不需要数据库、Redis 或网络。`production/wall.tsv` 是固定 39 行样本，首列上下文、第二列类型（`cmd`/`evt`/`policy`/`read`/`hot`/`external`）、第三列聚合（可空）、第四列便利贴文本，Tab 分隔；`#` 开头是注释，程序也兼容带 BOM 的导出文件。把 `-wall` 换成自己的导出清单即可复用，注意先按这四列整理。

## 真实回显

| 文件 | 环境 | 复现什么 |
|---|---|---|
| `raw/principle-local.txt`、`raw/principle-linux.txt` | macOS 15 / Go 1.27.1、Ubuntu 24.04.1 / Go 1.24.5 | 5 张贴：命令 2 / 事件 3 / 比值 0.67 / 无聚合事件 1 |
| `raw/production-strict-local.txt`、`raw/production-strict-linux.txt` | 同上 | 39 张贴 / 4 个上下文 / 3 条告警，退出码 1 |
| `raw/production-dryrun-local.txt`、`raw/production-dryrun-linux.txt` | 同上 | 同样的 3 条告警，但退出码 0，可先灰度 |
| `raw/production-ci-local.txt` | macOS | `ci.sh` 在 STRICT=1 下拦截 |
| `raw/production-missing-local.txt`、`raw/production-missing-linux.txt` | 同上 | 文件不存在：stderr 报错，退出码 2，不静默放行 |
| `raw/production-badwall-local.txt`、`raw/production-badwall-linux.txt` | 同上 | 第 2 行列数为 3：stderr 报行号，退出码 2 |
| `raw/local-env.txt`、`raw/linux-env.txt` | 本机 / 远程 | 编译器与系统版本 |

远程实验目录：`/root/luban296-review-20261213`。只创建、写入与复制文件，未删除远程服务器上的任何容器、镜像、文件、目录或数据。

## 浮动说明

- 39 张便利贴与阈值（`min-ratio=0.6`、`max-ratio=1.5`、`hot-pct=15`、`max-evt=12`）都是固定样本与固定参数，重跑输出逐字一致；换样本或改阈值，告警数与比值会变。
- 0.6 / 1.5 / 15% / 12 是会议体检的经验起点，不是行业标准；它们只用来把“我觉得不对”变成可讨论的数字，不能替代领域专家的判断。
- `strict` 模式只要有一个上下文告警就退出 1；`dry-run` 保留所有告警文本但退出 0。接入 CI 时先用 `STRICT=0` 跑一周，确认告警都可解释再打开拦截。
- `bin/` 里是本机与远程各自编译出的二进制，仅用于采集无 `go run` 噪声的回显；换机器后重新 `go build` 即可。
