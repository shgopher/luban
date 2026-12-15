# 8.5 HTTP/1.1、HTTP/2、HTTP/3：可复跑账本与同一端口的三代协商

对应正文：[8.5 HTTP/1.1、HTTP/2、HTTP/3 (QUIC)](../../v2/L0-运行时底座/8-网络/8.5-HTTP1.1-HTTP2-HTTP3.md)。

本目录分两层：**原理版**固定输入、手算与输出三处对账；**生产版**用真实组件在 443 端口同时开 h1/h2/h3，并给出失败路径与可退动作。

## 原理版

```bash
cd principle
go run minimal.go                 # 100 请求 × 三种 Cookie 的连接数与头字节
go vet minimal.go                 # 与 main.go 分开 vet：两个文件各有一个 main
go run main.go                    # httptest TLS 服务，监听器数新建连接与收到字节
go vet main.go
```

- `raw-minimal-local.txt`：`go run minimal.go` 的本机回显，摘要 `7e4b1ba73dc532e15c1915681f5bac2be75d3105`。无 Cookie 47,100 → 4,629 B（省 90.2%）、500 B Cookie 96,100 → 5,515 B（省 94.3%）、4 KB Cookie 444,700 → 255,016 B（省 42.7%）。
- `raw-local.txt`：`go run main.go` 的一次本机回显。h1.1 新建 100/99/100 条连接，h2 都是 1 条；服务端收到 46.5/95.6/442.7 KB 与 4.2/4.6/252.6 KB。
- `raw-local-rerun.txt`：同一命令在 2026-12-14 的另一次本机回显（Go 1.27.1 / darwin）。连接数 100/100/100 与 1/1/1，字节数 46.9/95.1/442.1 KB 与 4.2/4.6/252.6 KB。**TLS 密文字节会漂**，跨次与跨机器只比对连接数和比例。
- 示例区没有留存远程原理版回显，因此正文不声称远程数值逐字一致；`minimal.go` 只有整数乘法与格式化，不含运行时相关的量。

## 生产版

前置：远程 Ubuntu 24.04.1 上能跑 Docker 29.10.2，443 的 tcp/udp 空闲；本地已编译 `prod/h3client/`（Go 1.24.5 + quic-go v0.59.0）。

```bash
# 远程：把 prod/ 整个目录传到自己的实验目录后执行
cd /root/luban85-verify-20261214/prod
bash run.sh
```

`run.sh` 只新建自己的证书目录与两个自建容器（全开三代 443、只开 h1/h2 的回退端口 18449）；容器已存在时改 `docker start`。`ROOT`、`H1_PORT`、`FALLBACK_PORT` 可用环境变量覆盖。脚本不修改宿主 nginx、防火墙或系统证书库，也不删除任何既有容器、镜像或目录。

- `Caddyfile`：`protocols h1 h2 h3` + 自签证书 + `Alt-Svc`；`respond "hello from {http.request.proto}"` 把服务端认定的协议回写。
- `Caddyfile-h1h2`：只开 h1/h2，用于回退对照。
- `h3client/main.go`：用 `http3.Transport` 发真 h3 请求，打印 `resp.Proto`；自签证书下设 `InsecureSkipVerify: true`，真实上线必须恢复 CA 校验。
- `raw-prod.txt`：一次完整回显，六幕依次为版本 / 证书 SAN / 三代同 URL / h3 超时而 h2 正常 / 自签证书 `(60)` / 停全开容器后 h2 仍 200。curl 8.5.0 带 nghttp2/1.59.0 但不带 HTTP/3，试过的 curl 8.11.1/8.15.0 镜像同样没有，所以 h3 客户端用 Go 补。

```text
hello from HTTP/1.1 curl_http_version=1.1
hello from HTTP/2.0 curl_http_version=2
alt-svc: h3=":443"; ma=86400
h3 status=200 OK proto=HTTP/3.0 body="hello from HTTP/3.0"
```

证据边界：没有注入丢包，没有用浏览器验证连接迁移，没有用受信任 CA 验证成功路径；正文对这三项都标了复现条件。
