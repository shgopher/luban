# 47.1 反向代理 · 可复现实验包

对应正文：[47.1 反向代理](../../../v2/L4-组件与技术/47-网关与入口/47.1-反向代理.md)。

这套实验只用三个容器（nginx 1.28.3 + 两台上游 + 一个五十来行的 Go 代理），把正文里每个数字跑出来：连接复用、TLS 段耗时、429、413、504、502、gzip 攒批、reload 时老 worker 被长连接钉住。

## 起环境

```bash
# 1. 证书（自签，CN=api.example.com，1 年）
bash make-certs.sh

# 2. 交叉编译上游与原理版代理（macOS 上跑，跑进 Linux 容器）
(cd upstream && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o ../upstream-linux-arm64 .)
(cd proxy    && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o ../proxy-linux-arm64 .)

# 3. 起容器
docker compose up -d
docker cp nginx/nginx.conf rp-nginx:/etc/nginx/nginx.conf
docker exec rp-nginx nginx -t && docker exec rp-nginx kill -HUP 1

# 4. 跑实验
bash verify.sh          # 一次跑完 reuse/tls/429/413/sse/stat/reload
bash verify.sh reuse    # 或只跑某一步
bash deadconn.sh        # 死连接与重试（要等两个 65 秒窗口）
```

`docker compose` 需要能拉 `nginx:1.28-alpine` 与 `alpine:3.20`。

## 端口与角色

| 容器 | 端口 | 作用 |
|---|---|---|
| `rp-nginx` | 80 / 443 | 生产版配置；443 走 TLS，证书在 `nginx/certs/` |
| `rp-upstream` | 9001 | 上游 A，默认 `-idle 60s` |
| `rp-upstream2` | — | 上游 B，用于「一挂一好」的重试对照 |
| `rp-proxy` | 8080 | 原理版：五十来行 Go 反向代理，明文，直接转发到上游 A |

上游的 `/api/echo` 会回显「这条请求来自第几条连接（`conn`）、是这条连接上第几次复用（`seq`）」，正文里所有「长连接到底生效没有」的判断都靠这两个数字。

## 配置文件的六个版本

正文只展示 `nginx/nginx.conf`；其余五个是它的最小改动版，用来做对照实验，每一份都单独过了 `nginx -t`。

| 文件 | 与基准的差别 | 用来证明 |
|---|---|---|
| `nginx.conf` | — | 基准：长连接生效、2 台上游、15s 读超时 |
| `nginx-nokeepalive.conf` | 删掉 `proxy_http_version 1.1` 与 `Connection ""` | 上游 `conn` 每次递增、`ESTAB` 从 2 变 0 |
| `nginx-deadconn.conf` | `keepalive_timeout` 改 75s（大于上游 60s） | 死连接窗口：实测 nginx 会摘掉优雅关闭的连接 |
| `nginx-tight.conf` | `proxy_read_timeout` 改 1s | 504：`upstream timed out ... while reading` |
| `nginx-gzip.conf` | `/api/` 上开 `gzip`，类型含 `text/event-stream` | 事件攒批：5 条全挤在 0.972s |
| `nginx-broken.conf` | 证书路径写成 `.bak` | `nginx -t` 失败的真实输出与退出码 1 |

## 正文数字与出处对照

| 正文位置 | 数字 | 复跑方式 |
|---|---|---|
| 一条请求走了七步 | `tls=0.009s ttfb=0.019s`；复用后 `ttfb=0.0004–0.0006s` | `bash verify.sh tls` |
| 连接复用 | `conn=16/88 seq=1,2,3`（两条连接轮流承载）vs 短连接 `conn` 每次递增、`seq=1` | `bash verify.sh reuse`（内部会切到 `nginx-nokeepalive.conf`） |
| 连接复用 | 到上游 `ESTAB=2`（长连接）vs `ESTAB=0`（短连接） | `bash verify.sh stat` + 见下方「手工复跑」 |
| 原理版 | `xff='1.2.3.4, 192.168.65.1'`、`te=''` | `bash verify.sh headers` |
| 负载均衡 | `6664ms / 1000 / 2425` | `bash verify.sh balancer` |
| 缓冲 | `0.000/0.174/0.376/0.576/0.777s` vs gzip `0.991s×5` | `bash verify.sh sse`（内部会切到 `nginx-gzip.conf`） |
| 生产版实测 | `20×200 / 20×429`、`413`、`504 total=1.022s`、`7×502 / 5×504` | `bash verify.sh 429` / `413` / `tight` / `down` |
| 重试 | GET `urt=5.007,` 两个上游地址；POST 单地址 504 | `bash deadconn.sh` |
| reload | worker 数 `8 → 12 → 8` | `bash verify.sh reload`（需同时挂 6 条 SSE 流） |

## 手工复跑：reload 与连接状态

`verify.sh reload` 只打一次 worker 数；要看到「长连接把老 worker 钉住」，得同时挂住几条流：

```bash
W() { docker exec rp-nginx sh -c 'ps aux | grep -c "[n]ginx: worker process"'; }
for i in 1 2 3 4 5 6; do
  curl -sS --noproxy '*' --cacert nginx/certs/fullchain.pem \
    --resolve api.example.com:443:127.0.0.1 -N \
    https://api.example.com/api/stream/sse -o /dev/null &
done
sleep 0.3; docker exec rp-nginx kill -HUP 1; sleep 0.3; echo "reload 后: $(W)"; sleep 3; echo "流结束: $(W)"
```

连接状态的对照：

```bash
# 基准配置下连打 30 次，然后数连接
docker exec rp-nginx sh -c "ss -tn state established '( dport = :9001 )' | tail -n +2 | wc -l"
docker exec rp-nginx sh -c "ss -s" | grep TCP
```

## 已知偏差

- `--noproxy '*'` 必须带：本机开了 HTTPS 代理，不带会走 CONNECT 隧道，请求根本到不了本机 nginx。
- 容器内 PID 1 会屏蔽 `SIGSTOP`，所以上游用 `sh -c "... & wait"` 起，冻的是子进程（`docker exec rp-upstream2 kill -STOP $(cat /tmp/up.pid)`）。
- TLS 段 24ms 是本机 CPU 成本，本机 RTT 近似 0；真实网络里这一段是 2 个 RTT 加 CPU，所以正文只把它当「结构证据」，不当容量结论。
- `deadconn.sh` 的结论是「nginx 会摘掉优雅关闭的连接」，与许多文章的说法不同；这是本机 nginx 1.28.3 的实测，正文按实测写，并给出「真正会 502 的场景」。
