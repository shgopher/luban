# 68.4-redis-list：用 Redis 存名单与画像（生产版）

[68.4 名单与画像](../../../v2/L4-组件与技术/68-风控/68.4-名单与画像.md) 的生产版示例：名单带证据 JSON 与 TTL（`SET ... EX/PX`），画像标签带口径版本与更新时间；演示优先级匹配、灰名单到期自动退场、误加名单 `DEL` 撤销、审计日志，以及 Redis 不可达时降级到本地快照、`DRY_RUN=1` 只记录不拦截。

只依赖 Go 标准库（内置一个最小 RESP 客户端），不需要 `go get`。

## 跑起来

```bash
cd tools/examples/68.4-redis-list
docker network create luban-68.4-net
docker run -d --rm --name luban-68.4-redis --network luban-68.4-net redis:7.4.12-alpine

# 正常路径（Redis 7.4.12 + Go 1.27.1）
docker run --rm --network luban-68.4-net -v "$PWD":/app -w /app \
  -e REDIS_ADDR=luban-68.4-redis:6379 \
  golang:1.27.1-bookworm go run .

# 失败路径 1：Redis 不可达 → 降级到 snapshot.json
docker run --rm -v "$PWD":/app -w /app -e REDIS_ADDR=127.0.0.1:6399 \
  golang:1.27.1-bookworm go run .

# 可退：dry-run，只打印判定不真正拦截
docker run --rm --network luban-68.4-net -v "$PWD":/app -w /app \
  -e REDIS_ADDR=luban-68.4-redis:6379 -e DRY_RUN=1 \
  golang:1.27.1-bookworm go run .

# 清理
docker rm -f luban-68.4-redis && docker network rm luban-68.4-net
```

## 真实输出

环境：远程 Ubuntu 24.04 服务器上的 Docker，`redis:7.4.12-alpine`（`Redis server v=7.4.12`），Go `go1.27.1 linux/amd64`（`golang:1.27.1-bookworm`）。PTTL 与 1.5 秒短 TTL 的剩余毫秒会随运行时刻略有差异。

```text
== 1. 名单写入与有效期（PTTL 单位毫秒：正数=剩余时间，-2=已不存在）==
黑名单 u1001：证据={"evidence":"order=O-1001","by":"ops"}，PTTL=7775999638 ms
白名单 u2001：证据={"evidence":"merchant=M-88","by":"ops"}，PTTL=2591999727 ms
灰名单 ip-10.0.0.7：证据={"evidence":"rule=R12","by":"model"}，PTTL=604799823 ms
灰名单 ip-10.0.0.8：证据={"evidence":"rule=R12","by":"model"}，PTTL=1406 ms（1.5 秒后过期）

== 2. 名单匹配：优先级 黑 > 白 > 灰 > 规则 ==
1) u1001/dev-1234/ip-10.0.0.7 → 命中黑名单 → 直接拒绝（来源：Redis）
2) u2001/dev-5678/ip-10.0.0.7 → 命中白名单 → 放行（跳过后续规则）（来源：Redis）
3) u3003/dev-9abc/ip-10.0.0.7 → 命中灰名单 → 降额或加验证（来源：Redis）
4) u3003/dev-9abc/ip-10.0.0.8 → 命中灰名单 → 降额或加验证（来源：Redis）

== 3. 灰名单到期自动退场（不靠人工删）==
1.6 秒后： u3003/dev-9abc/ip-10.0.0.8 → 未命中名单 → 进入规则引擎（来源：Redis）
  PTTL(demo:risk:list:grey:ip-10.0.0.8) = -2，GET = <nil>

== 4. 误加名单的撤销（DEL + 审计）==
撤销前： u9999/dev-0001/ip-10.0.0.99 → 未命中名单 → 进入规则引擎（来源：Redis）
误加后： u9999/dev-0001/ip-10.0.0.99 → 命中黑名单 → 直接拒绝（来源：Redis）
DEL demo:risk:list:black:user:u9999 = 1，并写入删除审计
撤销后： u9999/dev-0001/ip-10.0.0.99 → 未命中名单 → 进入规则引擎（来源：Redis）

== 5. 画像圈选（tier=high，口径=v2，90 天内更新）==
  u1001 命中（tier=high scope=v2 updated=2026-12-18）→ 圈入
  u2002 排除：口径 v1 ≠ v2，标签已过期 108 天
  u3003 命中（tier=high scope=v2 updated=2026-12-18）→ 圈入
圈入 2 人：u1001,u3003

== 6. 审计日志（最近 3 条，最新在前）==
  {"op":"del","key":"demo:risk:list:black:user:u9999","by":"ops","evidence":"误报工单 T-77","at":"2026-12-18"}
  {"op":"add","key":"demo:risk:list:black:user:u9999","by":"ops","evidence":"误报工单 T-77","at":"2026-12-18"}
  {"op":"add","key":"demo:risk:list:grey:ip-10.0.0.7","by":"model","evidence":"rule=R12","at":"2026-12-18"}
```

失败路径 1（Redis 不可达，输出到标准输出，进程不 panic）：

```text
回源失败：dial tcp 127.0.0.1:6399: connect: connection refused → 降级到本地快照（2026-12-18T11:50:00+08:00）
决策（只读快照，不写 Redis）：
   u1001/dev-1234/ip-10.0.0.7 → 命中黑名单 → 直接拒绝（来源：快照兜底）
   u2001/dev-5678/ip-10.0.0.7 → 命中白名单 → 放行（跳过后续规则）（来源：快照兜底）
   u3003/dev-9abc/ip-10.0.0.7 → 命中灰名单 → 降额或加验证（来源：快照兜底）
   u3003/dev-9abc/ip-10.0.0.99 → 未命中名单 → 进入规则引擎（来源：快照兜底）
```

`DRY_RUN=1`（只截关键两行，其余与正常路径一致）：

```text
== DRY_RUN=1：只打印判定，不真正拦截 ==
1) u1001/dev-1234/ip-10.0.0.7 → 命中黑名单 → 直接拒绝（DRY_RUN：只记录不拦截，实际放行）
```