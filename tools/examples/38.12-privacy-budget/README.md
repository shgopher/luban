# 38.12 隐私计算：隐私预算实验与账本服务

对应正文：`v2/L3-质量属性/38-安全/38.12-隐私计算.md`。
两层都在这一个目录里：

| 层 | 入口 | 回答什么 |
|---|---|---|
| 原理版 | `cmd/laplace/main.go` | 拉普拉斯噪声怎么产生，ε、b、累计预算怎么换算 |
| 生产版 | `cmd/budget/main.go` | 真实 Redis 里怎么原子记账，超预算怎么拒绝，账本坏了怎么 fail closed |

## 环境钉死

- Go `1.27.1 darwin/arm64`（本机实测）
- Redis 镜像 `redis:7.4.1-alpine`（digest `sha256:c1e88455c85225310bbea54816e9c3f4b5295815e6dbf80c34d40afc6df28275`）
- `github.com/redis/go-redis/v9 v9.17.3`（见 `go.mod` / `go.sum`）

## 一、原理版：不装 Redis 也能跑

```bash
go run ./cmd/laplace
```

原始回显见 `raw.txt` 的「原理版」。要点：固定种子 `42`，同一个真值 `3000`，
ε=0.1 时 b=10、95% 上界 ±30，一次发布恰好 3003；重复 1000 次后均值标准差
从 4.47 收敛到 0.45，但累计 ε 从 1.0 涨到 100.0。

## 二、生产版：真实 Redis 账本

```bash
docker run -d --name lab-redis-3812 -p 56379:6379 redis:7.4.1-alpine
docker exec lab-redis-3812 redis-cli PING          # PONG

# 换一个空账本；privacy:budget:hospital-a 是本例自己的演示键
docker exec lab-redis-3812 redis-cli DEL privacy:budget:hospital-a

REDIS_ADDR=127.0.0.1:56379 BUDGET_LIMIT=1.0 TRUTH=3000 \
  LISTEN=127.0.0.1:58080 go run ./cmd/budget

# 另开一个终端；--noproxy '*' 避免本机代理劫持 127.0.0.1
curl --noproxy '*' 'http://127.0.0.1:58080/count?group=hospital-a&eps=0.1'
```

原始回显见 `raw.txt` 的「生产版」。前 10 次每次扣 0.10，第 10 次 `spent=1.00`
仍返回 200；第 11 次仍只请求 ε=0.1，但账本已满，返回 403 和
`{"error":"budget_exhausted",...}`。噪声每次不同，预算字段是稳定的。

## 三、失败路径（都复跑过）

1. `eps=0`：HTTP 400，`{"error":"eps_must_be_in_(0,1]"}`，预算不扣。
2. `REDIS_ADDR=127.0.0.1:1`：拒绝启动，最后一行
   `redis 不可用，拒绝启动：dial tcp 127.0.0.1:1: connect: connection refused`，退出码 1。
3. 预算耗尽：见上面第 11 次，HTTP 403，不再发布带噪结果。

## 四、可退

```bash
# 只重置本例的演示键，重新跑第 10+1 次实验
docker exec lab-redis-3812 redis-cli DEL privacy:budget:hospital-a

# 收工：Ctrl-C 停掉 go run；停容器不删镜像
docker stop lab-redis-3812
```

设计上不做 fail open：账本不可达时宁可不回答，也不退回「直接给真值」。
