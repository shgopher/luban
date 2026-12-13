# 30.10 微服务落地清单 · 示例区

对应正文：[30.10 微服务落地清单](../../../v2/L2-架构风格/30-微服务/30.10-微服务落地清单.md)。

两层演示：

- `principle/main.go`：纯 Go 标准库，把 3 个服务、3 条合法理由、六项基础设施和两项数据/值班检查写成固定输入，打印每项判断。不需要 Redis。
- `production/main.go`：把同一套规则接到真实 Redis 7.4.1（Ubuntu 24.04.1 / Linux 6.8.0-48-generic / Go 1.24.5，宿主端口 56384），从键里读门禁输入；`-seed` 幂等写入两份基线，`-dry-run` 只读不写，坏基线用于演示失败路径。

## 跑法

```bash
cd tools/examples/30.10-landing-checklist
go run ./principle

# 生产版：需要能连到 Redis；示例用 189.24.91.75:56384
go run ./production -addr 189.24.91.75:56384 -seed
go run ./production -addr 189.24.91.75:56384 -dry-run
go run ./production -addr 189.24.91.75:56384 -prefix=luban3010:bad: -dry-run   # 坏基线，退出码 2
go run ./production -addr 127.0.0.1:1 -dry-run                                # Redis 连不上，退出码 1
go run ./production -addr 189.24.91.75:56384 -prefix=luban3010:nope: -dry-run  # 基线不存在，退出码 2
```

`go run` 会把非零退出码包装成 `exit status N`；要拿真实 shell 退出码，先 `go build -o check ./production`，再执行 `./check ...`。

## 真实回显

- `raw/local-raw.txt`：本机 macOS arm64 / Go 1.27.1，连远程 Redis 的完整回显。
- `raw/remote-raw.txt`：远程 Linux / Go 1.24.5，连 `127.0.0.1:56384` 的完整回显，含 `seed`、好基线、坏基线、连不上、缺配置与回滚后复跑。

坏基线只用来演示门禁会拦住什么；回滚动作是 `-seed` 用 `SET` 把好基线覆盖回去，不删除任何键。
