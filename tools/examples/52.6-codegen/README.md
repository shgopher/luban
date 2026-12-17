# 52.6 代码生成：最小生成器示例

对应书稿：[52.6 代码生成：把规范和注释交给生成器](../../v2/L5-工程效能/52-持续集成/52.6-代码生成.md)。

## 跑法

本示例只依赖 Go 标准库。优先在装有 Docker 的 Linux 服务器上跑（实测环境：远程 Ubuntu 24.04.1，Docker 29.10.2，镜像 `golang:1.24.5-alpine`，容器内 Go 1.24.5 linux/amd64）：

```bash
docker run -d --name luban52-codegen \
  -v "$PWD":/work -w /work golang:1.24.5-alpine sleep 3600
docker exec -i luban52-codegen sh -c 'go version'
docker exec -i luban52-codegen sh -c 'go run gen.go -out out input.go'
docker exec -i luban52-codegen sh -c 'go run gen.go -out out -check input.go; echo "EXIT=$?"'
docker exec -i luban52-codegen sh -c "sed -i 's/| Token invalid |/| Token expired |/' out/error_code_generated.md"
docker exec -i luban52-codegen sh -c 'go run gen.go -out out -check input.go; echo "EXIT=$?"'
docker rm -f luban52-codegen
```

本地有 Go 1.20+ 时可直接跑 `go run gen.go -out out input.go`，不需要 module；`GO111MODULE=off` 只在个别异常环境里需要。

## 真实输出

完整回显见 `raw.txt`。关键几行：

```console
$ go run gen.go -out out input.go
generated 10 entries -> out/{code_generated.go,error_code_generated.md}
$ go run gen.go -out out -check input.go; echo "EXIT=$?"
OK: 2 file(s) up to date
EXIT=0
$ sed -i 's/| Token invalid |/| Token expired |/' out/error_code_generated.md
$ go run gen.go -out out -check input.go; echo "EXIT=$?"
drift: error_code_generated.md is out of date
1 file(s) out of date, run: go run gen.go -out out <input.go>
EXIT=1
```

## 浮动说明

- `ErrBind` 的 Code 是 `2 + 100001 = 100003`（第一个 const 块内序号 i=2），HTTP 码来自注释 `400`；正文手算与产物逐行对齐。
- `ErrPasswordIncorrect` 的注释格式不合规，回落成 `500 / Internal server error`，这是故意保留的失败路径样例。
- `raw.txt` 是远程 Docker 实测回显；不同 Go 版本只要语法兼容，生成结果逐字节相同。
- `out/` 目录由命令生成，不入库；`docker rm -f` 在验证后删除容器。
