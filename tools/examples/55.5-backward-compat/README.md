# 55.5 向后兼容 · 可运行示例

对应节：[55.5 向后兼容](../../v2/L5-工程效能/55-发布与回滚/55.5-向后兼容.md)

正文里的分类器代码是摘录；这里给完整程序、protobuf / OpenAPI / 事件 schema 样例、CI 脚本与远程 Docker 真实回显。

## 跑法

```bash
# 原理版（纯标准库，Go 1.24+）
GO111MODULE=off go run main.go

# 生产版（在示例目录执行；需本机 Docker，registry 需另起容器）
docker run --rm -v "$PWD:/work" -w /work/proto/safe bufbuild/buf:1.50.1 breaking --against ../old
docker run --rm -v "$PWD:/work" -w /work/proto/new  bufbuild/buf:1.50.1 breaking --against ../old
docker run --rm -v "$PWD:/work" -w /work openapitools/openapi-diff:2.1.7 \
  openapi/old.yaml openapi/safe.yaml --fail-on-incompatible
docker run --rm -v "$PWD:/work" -w /work openapitools/openapi-diff:2.1.7 \
  openapi/old.yaml openapi/new.yaml --fail-on-incompatible

docker run -d --name luban555-reg -p 28081:8080 apicurio/apicurio-registry:3.3.7
sh ci-check.sh
```

## 复现什么

原理版分类器三组场景（`main.go`）：

- ① 事件 schema v1→v2：删字段 + 改类型 + 加枚举 + 加必填带默认值 → `INCOMPATIBLE`（BREAKING 2，WARN 2，OK 1），退出码 1。
- ② HTTP 响应只加可选字段 → `COMPATIBLE`（0，0，1）。
- ③ HTTP 请求收紧必填 + 改默认值 + 改语义 → `INCOMPATIBLE`（BREAKING 2，WARN 1，OK 0）。

远程 Docker（Ubuntu 24.04 / Docker 29.10.2）`golang:1.24-alpine`（Go 1.24.13）输出见 `raw/01-remote-docker-go.txt`，与手算逐字一致。

生产版三道门：

- **buf 1.50.1**：`proto/safe`（只加 `coupon=4`）`buf_safe_exit=0`；`proto/new`（删 `status=3`、`amount int32→int64`）`buf_new_exit=100`。回显见 `raw/02-remote-docker-buf.txt`。
- **openapi-diff 2.1.7**：`old→safe` `Backward compatible`、`oas_safe_exit=0`；`old→new` `Broken compatibility`、`oas_new_exit=1`；只加必填 query 参数的 `param-only.yaml` 也 `oas_param_exit=1`。回显见 `raw/03-remote-docker-openapi-diff.txt`。
- **Apicurio 3.3.7**（Confluent 兼容 API `/apis/ccompat/v7`）：`BACKWARD` 模式下 v1 `200 {"id":1}`、v2safe `200 {"id":2}`、改名 `currency→curr` 的 v2breaking `409`（`curr at /fields/2`）、修复版 v2fixed `200 {"id":3}`。回显见 `raw/04-remote-docker-registry.txt`。
- **可退**：把 `proto/old/order.proto` 覆盖回 `proto/new/order.proto` 后 `buf_rollback_exit=0`；`openapi/rollback.yaml` 对比 `old.yaml` 得 `oas_rollback_exit=0`。回显见 `raw/05-remote-docker-rollback.txt`。
- **CI 脚本**：`ci-check.sh` 串起三道门，`PROTO_SAFE=OK`、`PROTO_NEW=FAIL(exit=100)`、`API_SAFE=OK`、`API_NEW=FAIL(exit=1)`、`REG_FIXED_HTTP=200 {"id":3}`、`CI_FAIL=1`。回显见 `raw/06-remote-docker-ci-check.txt`。

## 浮动说明

- 镜像版本全部钉死；换版本后 buf 报错行号、openapi-diff 排版或 registry 错误文本可能变化，退出码与 HTTP 状态码的语义不变。
- 远程只新建 `luban555-reg` 容器与 `/root/luban555-20261217/` 临时目录，验证后已清理，未触碰服务器上其他任务内容。