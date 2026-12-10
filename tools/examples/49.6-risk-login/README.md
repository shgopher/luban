# 49.6-risk-login：风险登录与设备指纹

[49.6 风险登录与设备指纹](../../../v2/L4-组件与技术/49-身份与访问管理/49.6-风险登录与设备指纹.md) 的配套示例，两层：

| 目录 | 回答什么 | 依赖 |
|---|---|---|
| `principle/` | 三层指纹各算出什么、一年漂移多少、碰撞率、找回率、分数手算、阈值曲线。`go run .` 直接跑 | 只要 Go |
| `prod/` | 真实 Redis 8.10.2（热态）+ PostgreSQL 16.16（冷态）：十步登录、可信设备 30 天上限与撤销、指纹找回、阈值回测、三条失败路径、observe 回滚 | Redis 8.x + PostgreSQL 16 + Docker + Go 1.21+ |

## 跑法

```bash
bash verify.sh
```

脚本自己起一个不落盘的临时 Redis（`--port 6391 --save '' --appendonly no`）和一个 `postgres:16-alpine` 容器（`--port 15433`），跑完都关掉。九段：环境、原理版、十步登录、Redis 键与 TTL、两条失败路径、两种存储回测、observe、可退。

单独跑：

```bash
cd principle && go run .

cd prod
go run . -mode demo          # 十步登录 + 可信设备上限
go run . -mode observe       # 只记录不干预
go run . -mode replay-pg     # 20 万条回测（PostgreSQL）
go run . -mode replay-redis  # 同一批数据（Redis Stream）
go run . -mode rescore       # 关掉 odd_hour，看代价
go run . -mode demo -redis 127.0.0.1:6399                                    # 失败路径 A
go run . -mode demo -pg "postgres://postgres:pgpass@127.0.0.1:15999/risk?sslmode=disable"  # 失败路径 B
```

## 真实输出

| 文件 | 内容 |
|---|---|
| [principle/REPORT-principle.txt](principle/REPORT-principle.txt) | 三层指纹、漂移表、碰撞、找回、手算、阈值 |
| [prod/REPORT-prod.txt](prod/REPORT-prod.txt) | `verify.sh` 全量输出（Redis 8.10.2 / PostgreSQL 16.16 / Go 1.27.1 / go-redis v9.7.0 / pgx v5.7.2） |

原理版的关键六行：

```text
| L1（UA+IP+语言）             | 94.0% | 100% | 零成本，换网即变       |
| L2 常见做法（canvas+字体+屏幕）| 44.0% | 100% | 开源指纹库的默认口径   |
| L2 全字段哈希（含 UA 版本）    | 85.5% | 100% | 特征最全，升级即变     |
| L2 慢变组哈希                 | 0.65% | 8%   | 丢了一些区分度         |
| L2 慢变组 + 服务端 device_id  | 0.06% | —    | 要多存一份索引         |

一年后有 442 台设备的 device_id 丢了（22.1%）。L2 慢变组找回 414 台（94%）；全字段与 L1 各 0 台。
```

## 五个可复用的结论

1. **漂移率由"哈希里放了什么"决定，不由字段多少决定。** 把 UA 版本哈希进去，月均漂移 85.5%；只哈希慢变组（平台、显卡、时区、语言、屏幕、dpr），0.65%。差两个数量级，代码只差一行。
2. **指纹只能召回，不能认定。** 2000 台设备只落在 1810 个哈希上，最大一桶 4 台、18.4% 撞桶。所以 `recall-unverified`（找回了但全字段不一致）只给无感挑战，绝不给零打扰——生产版第 6 步就是"同型号机器被认成别人"。
3. **可信设备要三条硬约束**：30 天滑动过期（实测 `TTL` = 2592000）、上限 10 台（实测第 11 台踢 d-01）、撤销时三处一起清。少清索引的后果是可测量的：只删 zset 时设备 10 台、索引 12 条。
4. **风控挂掉必须 fail-open。** 这和 49.5 的令牌轮转相反，判据是"有没有不依赖该组件的兜底"：登录还有密码 + MFA + 事后审计，轮转没有。
5. **阈值是预算问题，不是安全问题。** 同一批数据：阈值 30 挑战 3.31%、抓 94.6%；阈值 85 挑战 0.39%、抓 64.8%。分档后 3.31% 的打扰面里只有 0.63% 要付短信钱。

## 边界（没验的部分）

- **单机 Redis**：没验 Cluster / Sentinel / 主从切换。Cluster 下 Lua 脚本要求所有 key 同槽，`rsk:dev:*` 与 `rsk:idx:*` 需要加同样的 hash tag 才能放进一个脚本。
- **数据全是合成的**：设备分布、升级频率、清缓存概率、欺诈率 0.5% 都是代码里写死的假设值。真实的漂移率、覆盖率、误杀率必须在自己的标注数据上重跑，不能照抄任何一个百分数。
- **没验真实 IP 情报源**：`velocity`、`bad_ip`、`hosting` 三个信号在示例里是布尔入参，没有接 GeoIP 库或商业情报 API，也没有量它们的 RTT。
- **没验设备侧**：`device_id` 的下发、Cookie 属性（`HttpOnly` / `SameSite`）、L3 的 Keychain / TEE / App Attest 都只有服务端视角，客户端没写。
- **写入耗时不能当性能结论**：PG 慢是因为它落盘（WAL），Redis 用的是不落盘配置。这组数字对比的是"要不要留下可回查的数据"，不是"谁更快"。
- **回测规模**：20 万条、单机。真实流量下 `login_event` 要按时间分区，回测走只读副本，这部分没做。
