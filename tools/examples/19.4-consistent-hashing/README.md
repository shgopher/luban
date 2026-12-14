# 19.4 一致性哈希 · 示例区

对应正文：[19.4 一致性哈希](../../../v2/L1-分布式原理/19-数据分区/19.4-一致性哈希.md)。

本目录有两个演示，对应正文的「原理版」和「生产版」：

- `ring.go` —— 原理版：40 行左右的 Go 程序，把 token 排成环、统计负载与迁移。
- `prod/` —— 生产版：nginx `hash $uri consistent` 的真实配置与落点数据。

## 一、原理版 ring.go

前置：Go 1.21+（本机实测 go1.27.1）；无需任何外部依赖。

```bash
cd tools/examples/19.4-consistent-hashing
go run ring.go
```

真实回显（`raw.txt`，2026-12-14，本机 go1.27.1 darwin/arm64）：

```
3 节点 × 1 token：负载份额 64729/28251/7020
增加第 4 个节点：迁移 32.9% 的 key（理想 25%）
```

要点：负载份额 64729/28251/7020 ≈ 64.7%/28.3%/7.0%，来自「3 个随机 token 切环」的固有方差；迁移 32.9% 是单次波动，期望是 25%。哈希函数里的 splitmix64 finalizer 用来打散相似 token，去掉它会出现严重聚簇。

浮动说明：哈希函数与输入字符串都钉死，输出在任意 Go 版本上可复现（整数溢出行为由 Go 规范固定）。改动 `keys` 常量或 `node-%d#%d` 命名会改变数字，属预期。

## 二、生产版 prod/

前置：Docker（本机实测 29.9.2）。用 `nginx:1.27-alpine` 官方镜像，一致性哈希由 nginx 的 ketama 实现提供，每节点默认 160 个虚拟节点。

三份配置：

- `nginx-3.conf` —— 3 节点基线；
- `nginx-4.conf` —— 加第 4 个节点；
- `nginx-3-down.conf` —— node-3 标 `down`，模拟宕机。

### 2.1 三步节点分布

```bash
cd tools/examples/19.4-consistent-hashing/prod
docker run --rm -d --name lb -p 18080:80 \
  -v "$(pwd)/nginx-3.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine
for i in $(seq 1 200); do curl -s --noproxy '*' "http://127.0.0.1:18080/user/$i"; done \
  | sort | uniq -c
```

真实回显（200 个 key）：

```
  55 node-1
  73 node-2
  72 node-3
```

### 2.2 扩容：3 → 4 节点

先用 3 节点配置记录落点到 `before1000.txt`（1000 个 key），再换成 4 节点配置记录到 `after1000.txt`，对比：

```bash
docker rm -f lb
docker run --rm -d --name lb -p 18080:80 \
  -v "$(pwd)/nginx-4.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine
# 两次各跑一遍：for i in $(seq 1 1000); do echo "$i $(curl -s --noproxy '*' http://127.0.0.1:18080/user/$i | tr -d '\n')"; done
```

真实回显（`raw-prod.txt`，1000 个 key）：

```
3 节点分布: 311 node-1 / 354 node-2 / 335 node-3
4 节点分布: 230 node-1 / 228 node-2 / 257 node-3 / 285 node-4
迁移 285/1000 = 28.5%（理想 25%）
```

迁移比例等于新节点份额（都是 28.5%），因为新节点的 key 全部来自旧节点。

### 2.3 节点宕机

换成 `nginx-3-down.conf`：

真实回显（`raw-prod.txt`，1000 个 key）：

```
分布: 499 node-1 / 501 node-2
原本落 node-3 的 335 个 key → node-1: 188 个, node-2: 147 个
原本落 node-1/2 的 key 被误迁: 0/1000
```

只有宕机节点的 key 重新分布，其余零误迁——这是取模分区做不到的。

### 2.4 清理与回退

```bash
docker rm -f lb          # 关掉实验容器
```

回退非一致性哈希：把配置里的 `hash $uri consistent;` 换成 `hash $uri;`（普通哈希）或删掉整个 upstream 用默认轮询。

浮动说明：nginx 的 ketama 虚拟节点位置由 nginx 版本内的算法固定，同一版本、同一批 key 的落点可复现；换 nginx 版本可能改变分布，属预期。落点原始数据 `before1000.txt` / `after1000.txt` / `down1000.txt` 一并保留，便于核对。
