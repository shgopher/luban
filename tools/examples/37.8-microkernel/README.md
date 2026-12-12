# 37.8 微内核与插件化示例区

对应正文：[37.8 微内核与插件化](../../v2/L3-质量属性/37-扩展性/37.8-微内核与插件化.md)。

两层演示：

- `host/main.go`：原理版，Go 标准库单文件，进程内「接口 + 注册表 + 服务查找 + 异常兜底」。不加载 `.so`，`go run ./host` 就能复现契约校验、经内核通信、panic 兜底、热卸载四件事。
- `production/`：生产版，用 Go `plugin` 包把三个插件编译成 `.so` 动态加载，插件与宿主共享 `contract/` 契约包；`production/host/run.sh` 一键构建 + 运行 + 演示可退。

## 跑法

前置：Go 1.27+（本机为 go1.27.1 darwin/arm64）。所有命令在本示例区根目录执行。

```bash
cd tools/examples/37.8-microkernel
go run ./host                       # 原理版
sh production/host/run.sh           # 生产版：构建 .so + 运行 + 可退
```

`run.sh` 做了三件事：`go build -buildmode=plugin` 生成 `email.so / bad.so / boom.so`；`go run ./production/host` 正常加载；`PLUGINS_ENABLED=off go run ./production/host` 走内置兜底。

## 真实回显

- `raw/principle-raw.txt`：加载四插件（bad 版本不符被拒）、调度四插件（email 经内核用 sms、boom panic 被兜、ghost 不存在走兜底）、卸载 boom 后 email 照常。
- `raw/production-raw.txt`：`.so` 加载（版本不符被拒、缺失文件报错但不阻断）、调度降级、可退到内置实现。

## 数字 / 边界

- 两段回显都是本机真实运行输出（`go run`，无「预期输出」）。`u1001` / `1234` / `欢迎注册` 是示例数据。
- Go `plugin` 的硬约束：宿主与 `.so` 必须**同 Go 版本、同模块、同构建参数**，否则 `plugin.Open` 报 `plugin was built with a different version of package ...`。生产上要么把插件与宿主一起构建发布，要么改用编译期注册（见正文「什么时候别用」）。
- `.so` 是构建产物，不入库；`run.sh` 每次重跑都会重新生成。插件 `init()` 在 `plugin.Open` 时执行，这是 Go 的机制，不是本示例特有。
- `plugin` 包在 Windows 上不可用；本示例在 macOS arm64 实测。Linux 可用，`plugin` 包本身跨平台有限制，正文已写明。
- 示例没有接配置中心、日志系统、超时上下文；真实上线这三样缺一不可。
