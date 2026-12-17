# 55.8 应用框架 · 可运行示例

对应节：[55.8 应用框架：启动七步、配置选项、退出路线](../../../v2/L5-工程效能/55-发布与回滚/55.8-应用框架与启动顺序.md)

正文里的代码是节选；这里给完整程序与远程真实回显。

## 目录

- `principle/`：原理版，单文件纯标准库（`main.go`、`go.mod`、`config.json`）
- `prod/`：生产版，真实框架 `go.uber.org/fx v1.23.0`（`main.go`、`go.mod`、`go.sum`）
- `run-principle.sh`、`run-prod.sh`：远程 Docker 验证脚本
- `raw/01-remote-docker-principle.txt`：原理版原始回显
- `raw/02-remote-docker-fx.txt`：生产版原始回显

## 跑法（远程 Ubuntu 24.04.1 + Docker 29.10.2，优先远程）

把 `principle/`、`prod/` 与两个脚本放到远程的 `/root/luban558-20261217/`，然后：

```bash
# 原理版：golang:1.24.5-alpine（Go 1.24.5）里编译并跑 9 次（3 种模式 × 3 次）
sh /root/luban558-20261217/run-principle.sh

# 生产版：同一个镜像里编译 fx 程序并跑 5 个场景
sh /root/luban558-20261217/run-prod.sh
```

本地手动跑（Go 1.24+）：

```bash
cd principle
go build -o app . && ./app -config config.json   # 另开终端 kill -TERM <pid>
./app -version                                   # 只打印版本，rc=0
./app -addr 127.0.0.1:70000 -log-level verbose -timeout 1ms  # 第 5 步一次报 3 条错，rc=1
./app -config config.json -serial                # 串行退出
./app -config config.json -timeout=100ms         # 100ms 预算超时，rc=1

cd ../prod
go build -o fxapp . && ./fxapp -addr 127.0.0.1:18088  # 另开终端 kill -TERM <pid>
```

## 原理版复现什么

`principle/main.go` 274 行，把正文七步全部实现：

1. 解析 flag（记录哪些 flag 被显式传入，实现 flag > 环境变量 > 文件 > 默认值）
2. `-version` 短路，退出 0
3. 读 JSON 配置 + 环境变量
4. `Complete` 补默认值
5. `Validate` 用 `errors.Join` 聚合全部错误
6. 初始化日志
7. 装配并运行，等 SIGTERM/SIGINT 后执行 hook

三个 hook 按正确退出顺序注册：`drain-http` 80ms → `sync-log` 400ms → `close-db` 30ms。

| 配置 | 手算 | 远程 Docker 3 次实测 elapsed | hooks_done | 退出码 |
|---|---|---|---|---|
| 默认并行（预算 1.5s） | max = 400ms | 400.7 / 443.6 / 458.4 ms | 3/3 | 0 |
| `-serial`（预算 1.5s） | sum = 510ms | 614.8 / 521.5 / 601.3 ms | 3/3 | 0 |
| 并行 + `-timeout=100ms` | 2/3 完成，超时 | 100.8 / 104.0 / 302.8 ms | 2/3、2/3、1/3 | 1 |

测试时远程 1 核云主机 load average ≈ 23，`time.Sleep` 有明显调度抖动，所以实测比标称大且方差大（例如串行 521–615ms、第三次超时 302.8ms 才触发）；三组关系——并行≈最慢 hook、串行≈三者之和、100ms 预算必然超时——稳定成立。

另外两条实测：`-version` 输出 `order-api v1.8.0`、`rc=0`；三个非法参数一次报全三条错误、`rc=1`（见 raw/01）。

## 生产版复现什么

`prod/main.go` 使用真实应用框架 `go.uber.org/fx v1.23.0`（`go.sum` 钉死全部依赖），三个组件 `newDB → newStore → newHTTPServer` 各自在 `fx.Lifecycle` 注册 `OnStart/OnStop`，依赖链决定注册顺序，fx 保证启动正序、退出逆序、启动失败逆序回滚。

远程 Docker 实测的五个场景（完整输出见 `raw/02-remote-docker-fx.txt`）：

1. **正常**：`healthz=ok`；启动 `db → store → http`；`kill -TERM` 后 `stop http begin → stop http done → stop store → stop db → stopped cleanly`，`rc=0`。
2. **OnStart 失败**：`-fail-at=store` → `start db`、`start store`、自动回滚 `stop db`、`start failed: store: 迁移版本不匹配`，`rc=1`。
3. **端口占用**：同端口起第二个实例 → `start db`、`start store`、回滚 `stop store → stop db`、`start failed: ... bind: address already in use`，`rc=1`。
4. **退出超时（钩子尊重 ctx）**：`-slow-stop=1s -stop-timeout=200ms` → 200ms 时 `stop failed: context deadline exceeded`，钩子收到 `ctx done` 后返回，`rc=1`。
5. **退出超时（钩子无视 ctx）**：加 `-ignore-ctx` → 同样 200ms 返回 `context deadline exceeded`，但没有 `ctx done`，`stop store`/`stop db` 未执行，进程被强退，`rc=1`。

关键结论：`fx.StopTimeout` 只被 `app.Run()` 自动使用；示例是手动 `app.Start` + `app.Stop(ctx)`，必须自己按 `-stop-timeout` 构造带超时的 ctx（正文与代码注释都标注了这一点）。

## 清理

远程只创建了 `/root/luban558-20261217/` 临时目录，所有容器都用 `docker run --rm` 未落盘；验证完成后已 `rm -rf` 该目录，未触碰服务器上既有容器、网络与数据。