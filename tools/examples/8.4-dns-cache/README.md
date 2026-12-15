# 8.4 DNS 解析链路与缓存 · 示例区

对应章节：[8.4 DNS 解析链路与缓存](../../../v2/L0-运行时底座/8-网络/8.4-DNS解析链路与缓存.md)

## 目录

- `principle/main.go`：原理版。纯 Go 标准库，用虚拟时钟演示「缓存命中 → 递减 TTL → 到期回填 → NXDOMAIN 负缓存」，不依赖真实 DNS。
- `prod/dns.go`、`prod/go.mod`、`prod/go.sum`、`prod/run.sh`：生产版。`dns.go` 同时实现 `auth`（权威）与 `cache`（带 TTL 缓存的递归）两个子命令；依赖 `github.com/miekg/dns v1.1.62` 钉死。
- `raw/principle-local.txt`、`raw/principle-remote.txt`：本机与远程原理版回显。
- `raw/production-remote.txt`：远程生产版完整回显（真实委派链、TTL 递减、负缓存、SERVFAIL、回滚、端口释放）。

## 跑法

### 原理版（本机 / 远程都可）

```sh
cd principle
GO111MODULE=off go run main.go
GO111MODULE=off go vet main.go
```

### 生产版（Linux）

```sh
# 远程 Ubuntu 24.04.1 / Go 1.24.5 / bind9-utils(DiG 9.18.39)
ssh root@<host> 'mkdir -p /root/luban84-dns'
scp prod/{dns.go,go.mod,go.sum,run.sh} root@<host>:/root/luban84-dns/
ssh root@<host> 'cd /root/luban84-dns && sh run.sh'
```

`run.sh` 只写 `/root/luban84-dns/` 目录，只在 `127.0.0.1:15353/15354` 起两个自建进程，结束前停进程并确认端口释放；不修改 `/etc/resolv.conf`、不碰系统 DNS，也不删除远程既有容器、镜像、文件或实验产物。

## 真实输出（摘要）

原理版两端逐字一致：

```text
t=0  www     ip=203.0.113.10  ttl=30 from=authority
t=5  www     ip=203.0.113.10  ttl=25 from=cache
t=30 www     ip=203.0.113.20  ttl=30 from=authority
t=6  missing ip=NXDOMAIN      ttl=15 from=authority
t=20 missing ip=NXDOMAIN      ttl= 1 from=cache
```

生产版关键回显：

```text
www.luban.test.		30	IN	A	203.0.113.10   # t0
www.luban.test.		27	IN	A	203.0.113.10   # t3
www.luban.test.		24	IN	A	203.0.113.10   # t6：权威已改新 IP
www.luban.test.		30	IN	A	203.0.113.20   # t31：旧缓存到期后放行
;; Got answer: status: NXDOMAIN ... SOA ... 15
;; Got answer: status: NXDOMAIN ... SOA ... 12
;; Got answer: status: SERVFAIL
www.luban.test.		30	IN	A	203.0.113.10   # 回滚后
"edns0-client-subnet 189.24.91.0/24"                  # 8.8.8.8 回显的 ECS 网段
```

## 浮动说明

- 生产版 `dig +trace` 返回的根服务器、TLD 服务器和往返毫秒数由公网决定，重跑会变；正文只把「根 → `com` → `qq.com` → 权威」这段委派结构和 TTL 数值当结论。
- TTL 的绝对值 30/15 秒是演示选的小值，便于一分钟内跑完；真实域名按切换窗口设置，正文另给变更前降 TTL 的口径。
- 服务端日志里的 UDP 临时端口、dig 的 `id`、往返毫秒数会漂；可复跑结论是 `MISS/HIT/FAIL` 的模式与 TTL 递减序列。
- 本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 跑原理版输出逐字一致；生产版由远程 Linux 真机执行，未在 macOS 上冒充 Linux 回显。
