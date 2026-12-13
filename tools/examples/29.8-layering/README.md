# 29.8 从领域模型到代码模型：可复跑示例

对应节：[29.8 从领域模型到代码模型](../../../v2/L2-架构风格/29-领域建模与边界/29.8-从领域模型到代码模型.md)

## 环境（本机实测）

- macOS / darwin-arm64
- `go version go1.27.1 darwin/arm64`
- `golangci-lint has version v1.52.2 built with go1.20.4`
- `Python 3.13.12`（本示例的检查器不用 Python）

## 原理版：Go 标准库写的分层依赖检查器

检查器只读源码的 import 边，不编译、不连接数据库。

```bash
cd tools/examples/29.8-layering

# 坏样例：领域层反向依赖基础设施 + 订单聚合直接 import 库存聚合
go run ./cmd/layering fixtures/bad shop/order/
# 退出码 1；原始回显 raw/01-principle-bad.txt

# 修好后的样例
go run ./cmd/layering fixtures/clean shop/order/
# 退出码 0；原始回显 raw/02-principle-clean.txt
```

坏样例真实回显：

```text
ILLEGAL /domain/order/entity.go → shop/order/infrastructure/persistence
         domain 不能依赖 infrastructure（严格分层）
CROSS-AGG /domain/order/service.go → shop/order/domain/inventory
          聚合 order 直接依赖聚合 inventory：跨聚合必须走应用层

结论：发现 2 处违规
exit status 1
```

修好后真实回显：

```text
结论：分层依赖全部合规
```

## 生产版：golangci-lint depguard

```bash
cd tools/examples/29.8-layering/production

# 违规态
golangci-lint run ./bad/domain/pricing
# 退出码 1；原始回显 raw/03-depguard-bad.txt

# 修复态
golangci-lint run ./domain/pricing
# 无输出，退出码 0；原始回显 raw/04-depguard-clean.txt

# 失败路径：两个包互相 import，typecheck 先拦下，depguard 规则轮不到执行
golangci-lint run ./cycle/...
# 退出码 1；原始回显 raw/05-import-cycle.txt
```

违规态真实回显：

```text
bad/domain/pricing/price.go:3:8: `example.com/layered/infra/repo` is in the denylist (depguard)
import "example.com/layered/infra/repo"
       ^
```

import cycle 真实回显（节选）：

```text
cycle/domain/a/a.go:1: : import cycle not allowed: import stack: [example.com/layered/cycle/domain/a example.com/layered/cycle/infra/b example.com/layered/cycle/domain/a] (typecheck)
package a
```

## 配置与来源

- `.golangci.yml`：只开 `depguard`，把 `example.com/layered/infra` 列入 denylist，附一句自定义报错。
- `cmd/layering/main.go`：检查器完整源码；规则表在 `allow` 变量里，改它等于改架构决策。
- `fixtures/bad`、`fixtures/clean`：同一组文件，只差两行 import；两层用同一组数据对拍。
- 2026-11-22 四种工具（ArchUnit / depguard / go-arch-lint / import-linter）的双向验证日志在仓库 `审计报告/验证日志/2026-11-22/`；本目录只复跑了 Go 检查器与 depguard，其余工具未在本机重跑。

## 浮动说明

以上输出都是静态源码扫描，不依赖时间、网络或机器负载；同一份文件重跑逐字一致（退出码也一致）。`go run` 首次会花几秒编译缓存，不影响输出。
