# 47.3 路由与灰度：示例区

对应节：[47.3 路由与灰度](../../v2/L4-组件与技术/47-网关与入口/47.3-路由与灰度.md)

这里有两件东西：一个证明「切人不是切请求」的 Go 程序，和一套能真跑的 Nginx 灰度（含扩量、回滚、两条失败路径）。

## 一、原理版：粘性演示（Go）

```
go run sticky.go
```

输出（Go 1.27.1）：

```
按请求随机：请求 10.3%，被卷入 649/1000，跨版本 649
按用户哈希：请求 10.3%，被卷入 103/1000，跨版本 0
1-0.9^10 = 65.1%
```

1000 个用户 × 每人 10 次请求，权重 10%。`rand.NewSource(42)` 固定种子，所以结果可复现；换 Go 大版本时 `math/rand` 的实现可能变，数字会有几个人的抖动，结论不变。

## 二、生产版：Nginx 1.27 的按用户灰度

前置：Docker 可用，镜像 `nginx:1.27-alpine`（容器内 nginx/1.27.5）与 `hashicorp/http-echo:1.0.0`。

```
bash run.sh
```

脚本会自己建网络、起两个版本后端和入口，然后依次跑：粘性 → 10% 比例 → 扩到 25% → 回滚 → 失败路径 A（停掉 canary）→ 失败路径 B（写坏配置）→ 收尾复原。

本机实测输出（2026-12-11，macOS + Docker 29.9.2）：

```
### 粘性：同一个 uid 连打 10 次
  10 v2-canary

### 10% 时的 200 用户分布
 178 v1-stable
  22 v2-canary

### 10% -> 25%：只改 split_clients 百分比
nginx: configuration file /etc/nginx/nginx.conf test is successful
 148 v1-stable
  52 v2-canary
原 22 人中仍在灰度：22，被切回旧版：0

### 回滚：map 的 canary 桶改指 api_stable
 200 v1-stable

### 失败路径 A：只停掉 canary 实例
灰度用户 user-7  : 504
稳定用户 user-1  : 200

### 失败路径 B：配置漏了个右括号
nginx: [emerg] unexpected end of file, expecting "}" in /etc/nginx/nginx.conf:48
nginx: configuration file /etc/nginx/nginx.conf test failed
坏配置期间请求是否仍正常：200
```

## 会漂的数

- `178/22`、`148/52` 是按 uid 名字（`user-1`…`user-200`）哈希出来的固定落点，同一套 key 和盐下**不会变**；换成别的 uid 命名，数字就会变，比例仍然在 10% / 25% 附近。
- 失败路径 A 的 `504` 可能是 `502`，取决于容器停掉后那条 TCP 是被拒还是挂着等超时。两次实测分别见过 502 和 504。
- `netstat` 里的本地端口每次不同，要看的是**连接条数**（200 个请求后每个 upstream 仍是 1 条 ESTABLISHED）。

## 目录

```
sticky.go            原理版：按请求随机 vs 按用户哈希
conf/nginx.conf.base 10% 基线配置（run.sh 每次从这里复制）
conf/nginx.conf      run.sh 的工作副本
run.sh              生产版全流程脚本
```
