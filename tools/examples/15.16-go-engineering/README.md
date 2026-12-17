# 15.16 Go 应用篇之 Go 工程化示例

对应正文：[15.16 Go 应用篇之 Go 工程化](../../../v2/L0-运行时底座/15-语言运行时/15.16-Go应用篇之Go工程化.md)

## 基础跑法

```bash
cd tools/examples/15.16-go-engineering
go generate ./...
go vet ./...
go test -race ./...
go test -run 'TestRoutes|TestRecoveryAndStatusLog|TestRateLimit|TestCircuitBreaker' -v ./internal/app
make build
APP_ADDR=127.0.0.1:18090 ./bin/api -env prod -json &
curl -s -i http://127.0.0.1:18090/hello/go | head -6
curl -s http://127.0.0.1:18090/metrics
curl -s http://127.0.0.1:18090/version
kill -TERM %1
```

环境：Go 1.27.1、Docker 29.9.2、GoReleaser v2.18.3（本机 `/tmp/luban-tools/goreleaser`，非仓库内置）、air v1.67.7、devcontainer CLI 0.92.0。

## 本地开发（devcontainer / air / go work / Compose）

```bash
# 热重载：本机安装 air@v1.67.7 后
air -c .air.toml

# 多模块工作区
(cd workspace-demo && go run ./api)   # 输出 hello from shared

# Dev Container（VS Code 或 devcontainer CLI）
npx --yes @devcontainers/cli@0.92.0 up --workspace-folder .

# Compose 起 API + PostgreSQL 本地依赖
docker compose up -d --build
curl -s http://127.0.0.1:18089/version
docker compose down -v
```

真实输出见 `raw-dev.log`：`air` 修改源码后重新出现 `building...`、`running...` 与第二次 `listening`；`go work edit -json` 列出 `./api` 与 `./shared`；devcontainer `up` 返回 `{"outcome":"success",...}` 并执行 `postCreateCommand`；Compose 中 `api` 与 `db` 均为 `Up`、`db` 为 `healthy`，`/version` 返回 `{"built_at":"unknown","commit":"unknown","version":"0.1.0"}`。Compose 的 `db` 是本地依赖占位，示例业务代码尚未查询数据库。

## 版本注入、构建与发布

```bash
C=$(git rev-parse --short HEAD); T=2026-12-18T00:00:00Z
go build -trimpath \
  -ldflags="-s -w -X example.com/goeng/internal/version.Version=0.1.0 -X example.com/goeng/internal/version.Commit=$C -X example.com/goeng/internal/version.BuiltAt=$T" \
  -o /tmp/goeng-release/api-darwin-arm64 ./cmd/api
GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags="-s -w -X example.com/goeng/internal/version.Version=0.1.0 -X example.com/goeng/internal/version.Commit=$C -X example.com/goeng/internal/version.BuiltAt=$T" \
  -o /tmp/goeng-release/api-linux-amd64 ./cmd/api

# GoReleaser 本地快照（不发布到 GitHub）
goreleaser check
goreleaser release --snapshot --clean
APP_ADDR=127.0.0.1:18123 ./dist/api_darwin_arm64_v8.0/api &
curl -s http://127.0.0.1:18123/version
```

`.goreleaser.yaml` 配置 4 个平台（linux/darwin × amd64/arm64）、`tar.gz` 归档、`checksums.txt` 与 ldflags 注入；`.github/workflows/release.yml` 在推送 `v*` tag 时调用 `goreleaser release --clean`。`raw-release.log` 记录手工 `-ldflags` 构建的 `file`、大小、SHA-256 与 `/version` 输出；`raw-goreleaser.log` 记录 v2.18.3 的 `check`、快照产物、校验和与快照二进制 `/version`（`version=0.0.0-SNAPSHOT-e2103cc5`、`commit=e2103cc56267055af233e5c083bcbe3ecfcf99f4`、`built_at` 为构建时刻）。由于本机仓库没有远端 GitHub 仓库与 token，真实 tag 发布、Release 上传和云端 Actions 未验证。

```bash
# 容器构建也注入同一组元数据
docker build --build-arg VERSION=0.1.0 --build-arg COMMIT=$(git rev-parse --short HEAD) \
  --build-arg BUILT_AT=2026-12-18T00:00:00Z -t goeng-demo:local .
```

## 子演示

- `codegen-demo/`：`go tool` 固定 stringer v0.54.0、sqlc v1.31.1、buf v1.57.0、protoc-gen-go v1.36.12、wire v0.7.0，`generate.sh` 一条命令生成四类代码并跑 `buf lint` 与测试，见 [codegen-demo/README.md](codegen-demo/README.md) 与 `raw-codegen.log`。
- `observability-demo/`：`prometheus/client_golang` 注册 Counter/Histogram 与状态码标签，`otelhttp` 提取并继续注入 `traceparent`，见 [observability-demo/README.md](observability-demo/README.md) 与 `observability-demo/raw.log`。
- `raw-runtime.log`：`go vet`、`go test -race` 与限流/熔断/panic 恢复测试的真实输出。


## 基准测试（go test -bench / -benchmem / benchstat）

环境：Go 1.27.1 darwin/arm64（Apple M1）；`benchstat` 由 `go install golang.org/x/perf/cmd/benchstat@latest` 安装（本次在 `/tmp/luban-tools/benchstat`，不入库）。

```bash
go test -run TestJoinEqual ./internal/benchdemo
BENCH_IMPL=old go test -bench=BenchmarkJoin -benchmem -count=5 ./internal/benchdemo > /tmp/bench-old.txt
BENCH_IMPL=new go test -bench=BenchmarkJoin -benchmem -count=5 ./internal/benchdemo > /tmp/bench-new.txt
benchstat /tmp/bench-old.txt /tmp/bench-new.txt
```

真实回显节选（完整输出与 `benchstat -format csv` 见 `raw-bench.log`）：

```console
$ benchstat /tmp/bench-old.txt /tmp/bench-new.txt
Join-8  78.993µ ± ∞ ¹  2.257µ ± ∞ ¹  -97.14% (p=0.008 n=5)   # sec/op
Join-8  625.565Ki ± ∞ ¹  8.234Ki ± ∞ ¹  -98.68% (p=0.008 n=5) # B/op
Join-8  398.00 ± ∞ ¹  10.00 ± ∞ ¹  -97.49% (p=0.008 n=5)      # allocs/op
```

说明：`-count=5` 时 benchstat 报 `need >= 6 samples for confidence interval`，正式门禁建议 `-count=6` 起。`internal/benchdemo/join.go` 是两条实现（`+=` 与 `strings.Builder`），`join_test.go` 里通过 `BENCH_IMPL` 切换；数字会随机器与 Go 版本漂移。
