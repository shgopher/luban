# 73.9-state：前端状态管理与数据流的示例

[73.9 前端状态管理与数据流](../../../v2/L4-组件与技术/73-前端与客户端架构/73.9-前端状态管理与数据流.md) 的配套代码。分两层：

- `principle/state.mjs`：不依赖任何框架的 Node 脚本，一百多行把五件事跑一遍——新鲜 / 过期 / 失效（stale-while-revalidate）、并发去重与晚到响应不覆盖新值、乐观更新失败回滚、离线队列 + 幂等键重放、版本冲突（If-Match → 409）。
- `prod/server.mjs` + `prod/client.mjs`：真实 `@tanstack/query-core@5.108.8`（TanStack Query 5 的内核，React 的 `useQuery` 与 Vue 的 `useQuery` 底下都是它）对着一个真 HTTP 服务跑：`ETag` / `If-Match` 乐观锁、`Idempotency-Key` 幂等键、`Server-Sent Events`（SSE，服务器单向推送的长连接）实时失效。

## 目录

| 路径 | 内容 |
|---|---|
| `package.json` | `"type": "module"`，只依赖 `@tanstack/query-core@5.108.8` |
| `principle/state.mjs` | 原理版：假服务器 `FakeServer`（GET 计数、If-Match 版本校验、幂等键去重）+ `QueryStore`（缓存 / 过期 / 失效 / 请求编号 / 在飞去重） |
| `prod/server.mjs` | 生产版服务端：Node 内置 `node:http`，路由 `GET /api/orders/42`（带 `ETag: "vN"`、`?delay=` 人为拖慢）、`POST /api/orders/42/refund`（要 `If-Match`，对不上 409；可带 `Idempotency-Key`）、`GET /api/events`（SSE 推 `order.updated`） |
| `prod/client.mjs` | 生产版客户端：`QueryClient` + `QueryObserver`，七组场景逐一打真实统计 |
| `run.sh` | 一键复跑：写 `raw/00-env.txt`、`raw/01-principle.txt`、`raw/02-prod.txt` |
| `raw/00-env.txt` | 最近一次运行环境（node v22.23.2 / Darwin 24.6.0 arm64 / query-core 5.108.8） |
| `raw/01-principle.txt` | 原理版真实回显（23 行） |
| `raw/02-prod.txt` | 生产版真实回显（26 行） |

## 跑法

```bash
cd tools/examples/73.9-state
./run.sh          # 首次会自动 npm i @tanstack/query-core@5.108.8
# 或者分开跑
node principle/state.mjs
node prod/client.mjs
```

## 实测结论（2026-12-19，本机 macOS Darwin 24.6.0 arm64 / Node v22.23.2）

原理版：

- 新鲜 / 过期 / 失效：第 1 次读走网络（`fetches=1`），第 2 次命中缓存（`fetches=1`）；超过 `staleTime` 后第 3 次读先给旧值 v3、后台刷新后重画 v4（`fetches=2`）；`invalidate` 后再读，最后拿到 v5（`fetches=3`）。
- 并发去重：3 个调用方同时读同一 key，网络请求只发 1 次，三个结果版本一致。
- 竞态：带请求编号的实现把晚到的旧响应丢掉（`dropped=true`），缓存停在 v4；没有编号的朴素实现最终缓存是 v3——新值 4 被旧值 3 盖掉。
- 乐观更新：点退款立刻显示 `refunding`；服务端 500 后回滚成 `pending`、缓存标过期，后台重读仍是 `pending`（version=3）。
- 离线重放：带幂等键时同一批 3 条重发，3 条全被判重复，服务端总生效 3；不带幂等键同一批重发，总生效 6。
- 版本冲突：A 拿 `If-Match=3` 写成功升到 v4；B 还拿 3 写 → `409 version_conflict`，服务端仍是 `cancelled`。

生产版（`@tanstack/query-core` 5.108.8 + 真 HTTP）：

- 缓存命中：`staleTime` 300ms 内两次 `fetchQuery`，服务端 GET 只涨 1 次；`invalidateQueries` 后再读，GET 多 1 次。
- stale-while-revalidate：`QueryObserver` 订阅回调看到的状态序列 `v3 -> v3(fetching) -> v4`，重拉中途 `isFetching=true` 且 `data` 仍是旧值。
- 并发去重：3 个 `fetchQuery` 同时打同一 key，服务端 GET 只增加 1。
- 竞态：200ms 才回的 v4 被 10ms 回的 v5 顶掉，最终缓存 v5。
- 乐观更新与回滚：读到 v4 → UI 先改 `refunding` → 写成功（200）重读 v5 `refunded`；拿旧版本 v3 写 → 409 `version_conflict`，回滚重读仍是 v5 `refunded`。
- 实时同步：另一个客户端改单后，SSE 收到 `order.updated version=6` → `invalidateQueries` → 重读 v6（本次 5.1 ms，随机器浮动）。
- 幂等键：同一 `Idempotency-Key` 发两次，第二次 `duplicate=true`，服务端只写 1 次；不带幂等键的同一请求发两次，服务端写 2 次。
- 末尾统计：`GET=13 写=5 409 冲突=1 幂等去重=1 SSE 事件=5`。