# 8.10 反向代理与转发策略 — 可复现示例

对应节：[8.10 反向代理与转发策略](../../../v2/L0-运行时底座/8-网络/8.10-反向代理与转发策略.md)

两层演示都在这里：原理版是 34 行 Go 程序，生产版是固定版本 nginx 容器。本机 Go 1.27.1（macOS）与远程 Go 1.24.5（Ubuntu 24.04，Linux 6.8）跑原理版，去掉版本行后输出逐字一致。

## 原理版：四个改点收进 34 行

```bash
cd principle && go run main.go
```

真实回显见 `principle/local-principle.txt` 与 `principle/remote-principle.txt`：

```text
输入：X-Forwarded-For: 8.8.8.8，Connection: X-Debug，X-Debug: 1
  upstream path=/users/1 xff=8.8.8.8, 127.0.0.1 debug=""
/api/users/1 -> 200
/api/login -> 302 Location=/login
```

输入固定：每条请求都带伪造的 XFF、`Connection: X-Debug` 和 `X-Debug: 1`。读输出时看三处：`/api` 被去掉、`XFF` 被追加成链、`X-Debug` 被剥掉；`Location` 从内部地址变成 `/login`。需要 Go 1.20+（`httputil.ProxyRequest.SetXForwarded`）。

注意 `NewSingleHostReverseProxy` 默认带 `Director`，用 `Rewrite` 前必须把 `Director` 置 nil，否则会报 `ReverseProxy must have exactly one of Director or Rewrite set`。

## 生产版：nginx 1.27.5 的正反对照

```bash
cd production && bash run.sh
```

固定环境：`nginx:1.27.5-alpine`（容器内 `nginx version: nginx/1.27.5`）、本机 Docker 29.9.2、curl 8.7.1。脚本会创建容器 `luban810-nginx-20261214`（已存在则复用），把 `nginx.conf` 拷进去并 reload。完整回显见 `production/local-production.txt`。

端口：`18080` = 正面代理，`18081` = 反面代理；`19101` / `19102` 直连两个上游便于核对。四条探针都带同一组头：`X-Forwarded-For: 8.8.8.8`、`Connection: X-Debug`、`X-Debug: 1`。

| 探针 | 反面（18081） | 正面（18080） |
|---|---|---|
| `/api/users/1` | `xff=8.8.8.8 debug=1` | `xff=8.8.8.8, 192.168.65.1 debug=` |
| `/api-internal/debug` | 404，打到用户服务的 `/-internal/debug` | 200，打到 admin 的 `/debug` |
| `/apix` | 404，`/x` 被错误接走 | 404，无匹配路由 |
| `/api/login` | `Location: http://users.internal:9101/login?next=/` | `Location: http://127.0.0.1:8080/login?next=/` |

失败路径与回滚（同一份回显里可复跑）：

1. `nginx -t -c /etc/nginx/nginx-broken.conf`：`[emerg] unexpected "}" in /etc/nginx/nginx-broken.conf:9`，退出码 1，坏配置进不了运行配置。
2. 把坏配置拷进运行容器再 reload：`[emerg] unexpected "}"`；旧 worker 仍服务，随后 `curl` 返回 `200`。
3. 回滚：把仓库里的 `nginx.conf` 拷回容器、`nginx -s reload`，再 `curl` 仍返回 `200`。

正面代理的 XFF 右端是 `192.168.65.1`，这是 Docker 桥接网络里 nginx 看到的客户端地址；原理版跑在本机环回上，右端是 `127.0.0.1`。两组数据的客户端 IP 不同，但“右端由代理写入、左边由客户端提供”的结构一致。生产版 `proxy_redirect` 改写成对外绝对地址，原理版改写成相对路径，两者都达到“内部域名不外泄”的目的。

## 文件说明

- `principle/main.go` — 34 行原理版
- `principle/local-principle.txt` / `remote-principle.txt` — 本机与远程原样回显
- `production/nginx.conf` — 固定配置，含反面 8081 与正面 8080
- `production/nginx-broken.conf` — 故意漏分号的失败路径配置
- `production/run.sh` — 一键跑完四条探针与两条失败路径
- `production/local-production.txt` — 全部真实回显

## 浮动说明

- nginx 日志里的 `2026/12/14 ... [notice]` 时间戳跟运行时刻走；正文只引用错误类型、行号与退出码。
- 端口被占用时可改 `run.sh` 里的宿主端口映射，正文里的 URL 要跟着改。
- `192.168.65.1` 是本机 Docker Desktop 的桥接网关，换机器会变；这不改变 XFF 的左右顺序结论。
