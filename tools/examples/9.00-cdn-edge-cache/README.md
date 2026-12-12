# 9.00 CDN 上手：接入、缓存规则与刷新 —— 示例区

对应正文：`v2/L0-运行时底座/9-CDN与边缘/9.00-CDN上手.md`

## 这里有几样东西

| 文件 | 是什么 | 在哪跑 |
|---|---|---|
| `src/edgecache/main.go` | **原理版**：40 行 Go 程序模拟边缘缓存（缓存键 + TTL + 固化旧值 + 过期回源），不依赖任何组件 | 任何有 Go 的机器 |
| `src/origin/main.go` | **源站**：Go 写的静态文件服务，带 `Cache-Control` 头、`/time` 动态端点、请求日志 | Linux 服务器 |
| `setup.sh` | **生产版搭建**：装 nginx、编译部署源站、写 proxy_cache 边缘配置、起服务 | Ubuntu 24.04 服务器（root） |
| `run.sh` | **生产版验证**：MISS/HIT、固化、TTL 过期、缓存键、刷新、no-store、502/STALE、命中率统计、退 | 同一台服务器（root） |
| `raw.txt` | 上面全部步骤在真实服务器上跑出的回显，含真实报错 | — |
| `principle-raw.txt` | 原理版输出 | — |

## 跑法

### 原理版（1 分钟）

```bash
cd src/edgecache
go run main.go
```

预期输出见 `principle-raw.txt`：前三次请求只有第一次回源；源站改成 v2 后 TTL 内仍返回 v1；等 11 秒才看到 v2。

### 生产版（10 分钟，需要一台 Ubuntu 24.04 的 Linux 服务器 + root）

真实 CDN 的接入需要云厂商账号（实名认证、域名备案），本示例区没有；按施工清单口径，用 **nginx proxy_cache 在一台真机上模拟边缘节点 + 源站**，缓存语义与真实 CDN 一致（键、TTL、固化、刷新、no-store），正文已标注「真实接入未验证」。

```bash
# 本地把整个目录上传到服务器（或用你喜欢的方式）
scp -r 9.00-cdn-edge-cache/ root@<你的服务器>:/root/

# 在服务器上
ssh root@<你的服务器>
cd /root/9.00-cdn-edge-cache
bash setup.sh   # 装 nginx 1.24.0、编译源站、写配置、起服务
bash run.sh     # 跑全部验证，输出应与 raw.txt 段 5 对得上
```

## 哪些数字会漂

- 回显里的时间戳、端口号、命中率统计里 `$RANDOM` 生成的参数值每次都会变；
- 命中率 67% 来自 run.sh 第 10 步那 12 个固定请求（8 HIT / 12），照抄脚本应复现同值；
- 段 6/7 的公网 CNAME 链与 CDN 响应头是 2026-12-12 抓的，厂商调整调度域名后链路会变，但「域名 → CNAME → 边缘 IP」的形状不变；
- run.sh 第 3 步的 `EXPIRED` 与第 9 步的 `STALE` 依赖 sleep 11 秒与 TTL=10s 的相对关系，改 TTL 要同步改 sleep。

## 实测环境

- Ubuntu 24.04.1 LTS（x86_64，欧洲机房，公网直连）
- nginx 1.24.0 (Ubuntu apt 版)
- Go 交叉编译 `GOOS=linux GOARCH=amd64` 出的 cdn-origin（示例区含源码，服务器上 `apt install golang-go` 也能现场编译）
