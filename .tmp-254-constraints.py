from pathlib import Path
from datetime import datetime
import re
p = Path("v2/L1-分布式原理/25-并发、冲突与幂等/25.4-幂等设计与去重.md")
s = p.read_text(encoding="utf-8")

def rep(old, new):
    global s
    assert s.count(old) == 1, old[:70]
    s = s.replace(old, new)

new_sections = """## 唯一约束：让数据库当最后裁判

> 一句话：应用层的「先查后写」挡不住并发；唯一约束是数据库层面唯一原子的判重手段，它不是可选项，是幂等链路的最后一道裁判。

为什么需要它：两个请求同时到达，都执行 `SELECT ... WHERE key = ?`，都得到「没有」，然后都插入、都扣款。加锁能缓解，但锁会过期、会失效、会被绕过；唯一约束不会。

两种放法：

| 放法 | 怎么做 | 适合 | 注意 |
|---|---|---|---|
| **业务表唯一键** | `payments(order_id)` 或 `(tenant_id, order_id, action)` | 业务本身有自然唯一键 | 一个订单多次支付/退款时，键必须含动作 |
| **独立去重表** | `idempotency(scope, key)` 唯一 | 通用、跨业务、需要存结果 | 与业务同库同事务，或配 outbox |

```sql
-- 业务表：同一订单只允许一条支付记录
INSERT INTO payments (order_id, amount_cent)
VALUES ($1, $2)
ON CONFLICT (order_id) DO NOTHING
RETURNING id;

-- 去重表：占位；冲突说明这个动作已经有人处理过
INSERT INTO idempotency (scope, key, request_hash, status, expires_at)
VALUES ($1, $2, $3, 'PENDING', now() + interval '48 hours')
ON CONFLICT (scope, key) DO NOTHING
RETURNING status;
```

返回 0 行，说明已经存在。此时不要报 500，也不要继续执行业务——回滚，去读已有记录，按状态返回。

三个坑：

- **唯一键列允许 NULL**：PostgreSQL 里 NULL 彼此不相等，唯一约束对 NULL 形同虚设。幂等键列必须 `NOT NULL`。
- **把所有错误都当成唯一冲突**：唯一冲突有明确错误码（PostgreSQL 是 `23505`），连接失败、超时、死锁不能当成「已处理」。
- **用 `ON CONFLICT DO UPDATE` 覆盖结果**：重复请求可能看到被改写的响应；幂等场景优先 `DO NOTHING`，再读旧记录。

边界：唯一约束只保证「不许插第二条」，不保证「副作用只发生一次」。扣款、发短信这些副作用仍要放进同一个状态机/事务，或者用结果表 + outbox。

## 结果一起存：第二次请求要拿到同一个答案

> 一句话：只判重、不存结果，第二次请求会返回「重复」或空响应；调用方按失败处理继续重试，幂等就白做了。

调用方判断成功靠的是响应，不是你的数据库状态。第一次 200，第二次 409/500，调用方会认为失败，继续重试或告警。**存结果不是缓存优化，是幂等语义的一部分。**

要存什么：

| 字段 | 作用 |
|---|---|
| `status` | `PENDING` / `DONE` / `FAILED` |
| `http_status` | 首次返回的 HTTP 状态码 |
| `response` | 首次响应体（或可重建的稳定摘要） |
| `request_hash` | 同 key 换了参数时用来拒绝 |
| `expires_at` | 与幂等窗口一致，便于清理 |

```sql
CREATE TABLE idempotency (
    scope        text        NOT NULL,
    key          text        NOT NULL,
    request_hash text        NOT NULL,
    status       text        NOT NULL CHECK (status IN ('PENDING', 'DONE', 'FAILED')),
    http_status  int,
    response     jsonb,
    expires_at   timestamptz NOT NULL,
    PRIMARY KEY (scope, key)
);
```

重复请求的返回规则：

| 情况 | 返回 |
|---|---|
| 第一次成功 | `200` + 首次响应 |
| 同 key、同参数，已 `DONE` | `200` + 存的响应，不要返回「重复请求」错误 |
| 同 key、不同参数 | `409`，拒绝按新参数执行 |
| `PENDING` | `409` 或 `202`，让调用方稍后重试 |
| `FAILED` | 返回首次错误；是否允许重试由业务决定 |

四个坑：

- **响应里有时间戳、随机数、当前用户信息**：第二次返回的意义会变。要么存稳定快照，要么明确哪些字段不保证一致。
- **响应太大或含敏感信息**：限制大小、脱敏，或只存可重建的引用，别把整个大对象塞进幂等表。
- **结果只放在缓存里**：缓存过期或丢失后，第二次请求拿不到结果；最终结果要落库，缓存只做加速。
- **先存结果、后提交业务**：业务回滚了，结果却留着；必须同事务，或走 outbox。

## 同事务：占位、业务、结果一起提交

"""
rep("## 幂等记录必须与业务结果同事务\n\n", new_sections)

rep("""这是幂等实现里唯一会 “悄悄错” 的地方。两种典型错法：""",
"""这是幂等实现里唯一会 “悄悄错” 的地方。两种典型错法都假设去重和业务不在同一个事务里：""")

rep("""```sql
BEGIN;
-- ① 占位：唯一键冲突 -> 说明已处理过，回滚并返回旧结果
INSERT INTO transfer_dedup (idem_key, biz_id, status, created_at)
VALUES (?, ?, 'DONE', NOW());
-- ② 业务写入（与①同一个事务）
UPDATE account SET balance = balance - ? WHERE user_id = ? AND balance >= ?;
COMMIT;
```""",
"""```sql
BEGIN;

-- ① 占位：PENDING；返回 0 行说明 key 已存在，回滚后读旧记录
INSERT INTO idempotency (scope, key, request_hash, status, expires_at)
VALUES ($1, $2, $3, 'PENDING', now() + interval '48 hours')
ON CONFLICT (scope, key) DO NOTHING
RETURNING status;

-- ② 业务写入（与①同一个事务）
UPDATE account
SET balance = balance - $4
WHERE user_id = $5 AND balance >= $4;

-- ③ 同事务写结果；业务更新影响 0 行时，应用层要回滚
UPDATE idempotency
SET status = 'DONE', http_status = 200, response = $6
WHERE scope = $1 AND key = $2;

COMMIT;
```

应用层拿到占位返回 0 行时，不要继续执行：回滚，按 `PENDING / DONE / FAILED` 读旧记录，再决定返回什么。""")

# 反模式补充三行
rep("| 把 at-least-once 当成 exactly-once 来设计消费端 | 重复消费导致重复发券、重复加分 | 消费端按业务键去重，别假设消息只来一次 |",
"""| 幂等键列允许 NULL | 唯一约束对 NULL 不生效，去重形同虚设 | 列设 `NOT NULL`，或加生成列兜底 |
| 用 `ON CONFLICT DO UPDATE` 覆盖首次结果 | 重复请求看到被改写的响应 | 用 `DO NOTHING`，冲突后读旧记录 |
| 结果只放缓存 / 日志，不落库 | 缓存过期后重复请求拿不到结果 | 结果与业务同事务落库，缓存只做加速 |
| 把 at-least-once 当成 exactly-once 来设计消费端 | 重复消费导致重复发券、重复加分 | 消费端按业务键去重，别假设消息只来一次 |""")

now = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
s = re.sub(r"@LastEditTime: .*", f"@LastEditTime: {now}", s, count=1)
p.write_text(s, encoding="utf-8")
print("added constraints/result sections", now)
