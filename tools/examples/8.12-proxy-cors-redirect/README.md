# 8.12 代理链、跨域与重定向：示例区

对应节：[8.12 代理链、跨域与重定向](../../../v2/L0-运行时底座/8-网络/8.12-代理链、跨域与重定向.md)。

## 跑法

原理版（不依赖任何组件，固定输入）：

```bash
cd tools/examples/8.12-proxy-cors-redirect/principle
go run main.go
```

生产版（本机或 Linux 均可；会启动三个自己的进程，退出脚本只结束这些 PID）：

```bash
cd tools/examples/8.12-proxy-cors-redirect/production
bash run.sh
```

前置：`go` 与 `curl` 在 PATH 中；端口 `38091/38092/38093` 空闲。脚本用 `mktemp -d` 建临时目录编译二进制，不安装软件、不删除任何既有文件。

## 环境

| 环境 | Go | OS | 用途 |
|---|---|---|---|
| 本机 | go1.27.1 darwin/arm64 | macOS | 原理版 + 生产版 |
| 远程 | go1.24.5 linux/amd64 | Ubuntu 24.04.1 LTS，内核 6.8.0-48 | 原理版 + 生产版 |

远程只在自建目录 `/root/luban-812-proxy-20261214/` 写文件；登录用公钥，口令未落盘；没有删除远程任何内容。

## 真实回显

- `raw/local-principle.txt`、`raw/remote-principle.txt`：两端逐字一致，sha1 `4a6c9708…`。
- `raw/local-production.txt`、`raw/remote-production.txt`：去掉临时端口与 CRLF 后 47 行逐字一致，sha1 `907e9ed8…`。
- 生产版证据共 14 组：直连后端、信 1 跳、误配 2 跳、回滚、白名单命中、白名单未命中、预检、通配+凭证、反射 Origin、302 头、302 换方法、307 保方法、302→307 链、其余状态码。

关键判据行：

```text
raw-xff=[8.8.8.8, 127.0.0.1, 127.0.0.1] client=127.0.0.1 trust-hops=1
raw-xff=[8.8.8.8, 127.0.0.1, 127.0.0.1] client=8.8.8.8  trust-hops=2
xfp=https self-url=https://127.0.0.1:38091/who hop-header=(空)
Access-Control-Allow-Origin: https://app.example.test + Vary: Origin
decision=拒绝 reason=Allow-Origin=* 与 Allow-Credentials=true 不能共存
path=/landed method=GET   ← POST 经 302
path=/landed method=POST  ← POST 经 307
```

## 浮动说明

- `/who` 的 `remote=127.0.0.1:xxxxx` 是操作系统分配的临时端口，每次运行都变；判据只看 IP 与 `client=`。
- HTTP 响应头在 macOS 上是 CRLF、在 Linux 上是 LF；正文与头字段逐字一致。
- 示例里的 `mode=` 查询参数是为了在同一进程里复现 CORS 三态；生产里应改成环境变量或配置中心读取，`TRUST_HOPS` 已经是环境变量配置。
- 浏览器拦截 CORS 的行为由 `cors-check` 按规范复算响应头得出，**没有启动真实浏览器抓包**。要补这一项需要 Chrome/Firefox + 开发者工具或 CDP 环境；当前远程机器没有浏览器。
- 反向代理用 Go 1.24/1.27 的 `net/http/httputil.ReverseProxy`，它自己按标准追加 `X-Forwarded-For` 并剥离 `Connection` 列出的逐跳头；示例没有验证 Nginx 的等价配置，因为远程机器未安装 Nginx。

## 可退

`run.sh` 的 `trap cleanup EXIT` 只结束脚本启动的三个 PID。手工验证时，误配 `TRUST_HOPS=2` 后把后端改回 `TRUST_HOPS=1` 即可恢复；CORS 通配 + 凭证改成 `mode=safe` 后，非白名单 Origin 不再收到 `Allow-Origin`。
