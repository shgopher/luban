# 49.3 多租户策略分片验证报告

- 日期：2026-12-10
- 仓库：`/Users/shgopher/Desktop/family/luban`
- 目录：`tools/examples/49.3-permission-center/tenants/`
- 环境：macOS arm64、Go 1.27.1、SQLite 3.43.2、casbin v2.107.0
- 结论：**通过**。两租户按租户导出、每租户独立 Enforcer、路由层域校验、四条跨租户判定、单租户热更新隔离全部实测通过；`verify.sh` 退出码 0，导出文件在验证后未被修改。

## 1. 环境与命令

```bash
cd /Users/shgopher/Desktop/family/luban/tools/examples/49.3-permission-center/tenants
export GOFLAGS=-mod=mod GOMODCACHE=/Users/shgopher/Desktop/family/luban/.cache/gomod GOCACHE=/Users/shgopher/Desktop/family/luban/.cache/gocache
bash export-policy.sh
bash verify.sh
```

`verify.sh` 内部依次执行：建库（`schema.sql` + `seed.sql`）→ 按租户导出两次并 `cmp` → SQLite 计数与四条约束反例 → `go run .` → 复查导出文件未被修改。

## 2. 逐字真实输出

### 2.1 `bash export-policy.sh`

```text
$ bash export-policy.sh
== /Users/shgopher/Desktop/family/luban/tools/examples/49.3-permission-center/tenants/policy-t-001.csv
# 由 tenants/export-policy.sh 生成（tenant=t-001），不要手改
# tenant=t-001 p=8 g=3 total=11
p, admin, t-001, user, disable
p, employee, t-001, invoice, read
p, employee, t-001, order, read
p, finance, t-001, invoice, read
p, finance, t-001, order, read
p, manager, t-001, order, read
p, manager, t-001, order, refund
p, manager, t-001, order, update
g, u-alice, manager, t-001
g, u-bob, employee, t-001
g, u-frank, admin, t-001
== /Users/shgopher/Desktop/family/luban/tools/examples/49.3-permission-center/tenants/policy-t-002.csv
# 由 tenants/export-policy.sh 生成（tenant=t-002），不要手改
# tenant=t-002 p=5 g=3 total=8
p, admin, t-002, report, export
p, admin, t-002, user, disable
p, employee, t-002, order, read
p, manager, t-002, order, read
p, manager, t-002, order, update
g, u-carol, manager, t-002
g, u-dave, employee, t-002
g, u-erin, admin, t-002
```

单租户参数也支持（实测）：

```text
$ bash export-policy.sh t-001
== /Users/shgopher/Desktop/family/luban/tools/examples/49.3-permission-center/tenants/policy-t-001.csv
# 由 tenants/export-policy.sh 生成（tenant=t-001），不要手改
# tenant=t-001 p=8 g=3 total=11
p, admin, t-001, user, disable
...（其余 10 行与上面 t-001 文件一致）
```

（上面省略号处是同一文件的剩余行，单独导出与全量导出内容一致，`cmp` 也验证了两次全量导出一致。）

### 2.2 `bash verify.sh`（完整，退出码 0）

```text
== sqlite3 3.43.2 / go1.27.1 / work=/tmp/luban-49.3-tenants

== 建库 + 按租户导出（跑两次，验证幂等）
  ✅ policy-t-001.csv 两次导出一致（sha256 14b333ef5fd8）
  ✅ policy-t-002.csv 两次导出一致（sha256 6f8354063180）

== 每个租户的策略条数（数据库口径）
tenant_id  role_permission  user_role  total
---------  ---------------  ---------  -----
t-001      8                3          11   
t-002      5                3          8    

== 多租户约束验证（下面每条都应该失败）
  ✅ t-002 引用 t-001 私有的 finance 角色（复合外键） —— Error: stepping, FOREIGN KEY constraint failed (19)
  ✅ 把 t-001 的 alice 授予 t-002 的 manager（触发器拦租户错配） —— Error: stepping, tenant mismatch: account.tenant_id != user_role.tenant_id (19)
  ✅ 同一租户重复授予同一权限（复合主键） —— Error: stepping, UNIQUE constraint failed: role_permission.tenant_id, role_permission.role_id, role_permission.code (19)
  ✅ scope 拼错（CHECK） —— Error: stepping, CHECK constraint failed: scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global') (19)

== go run .（判定 + 路由 + 热更新隔离）
== ⓪ 加载租户分片（每租户一个独立 Enforcer）
模型：model.conf（r = sub, dom, obj, act；g = _, _, _）
策略目录：/tmp/luban-49.3-tenants/run1（已复制到临时副本，热更新只改副本）
  t-001  policy-t-001.csv  p=8 g=3 total=11  v-743b68a1
  t-002  policy-t-002.csv  p=5 g=3 total=8  v-27a39edc
内存里 enforcer 个数 = 2；策略总条数 = 19（各租户相加，没有全局共享快照）

== ① 判定与路由：四条必验 + 四条对照
  结果 want  got   请求                               说明
  PASS want=true  got=true  u-alice t-001 order:refund         t-001 manager 有退款 | enforcer[t-001] v-743b68a1
  PASS want=false got=false u-carol t-002 order:refund         t-002 manager 没有退款 | enforcer[t-002] v-27a39edc
  PASS want=false got=false u-alice t-002 order:refund         域≠enforcer 租户，路由拒绝 | 拒绝：请求域 t-002 ≠ enforcer 租户 t-001（路由层短路，不进判定）
  PASS want=false got=false u-alice t-002 order:read           t-002 无 alice 的 g 行，主体不可见 | enforcer[t-002] v-27a39edc
  PASS want=true  got=true  u-carol t-002 order:update         t-002 manager 有更新 | enforcer[t-002] v-27a39edc
  PASS want=false got=false u-alice t-001 invoice:read         t-001 manager 无发票读 | enforcer[t-001] v-743b68a1
  PASS want=false got=false u-frank t-001 report:export        权限码全局存在，t-001 未授出 | enforcer[t-001] v-743b68a1
  PASS want=true  got=true  u-erin t-002 report:export         t-002 admin 授出 report:export | enforcer[t-002] v-27a39edc

== ② 热更新隔离：只改并重载 t-002
  变更前：t-001 total=11 v-743b68a1；t-002 total=8 v-27a39edc
  变更前 t-002 carol 退款 = false；t-001 alice 退款 = true；t-001 bob 退款 = false
  已向 t-002 副本追加：p, manager, t-002, order, refund
  PASS want=false got=false 未重载 t-002 carol 退款                 进程内仍是旧快照 | enforcer[t-002] v-27a39edc
  已执行 t-002.e.LoadPolicy()（没有碰 t-001 的 enforcer）
  变更后：t-001 total=11 v-743b68a1；t-002 total=9 v-09635d8e
  版本号：t-001 v-743b68a1 → v-743b68a1（不变=true）；t-002 v-27a39edc → v-09635d8e（变=true）
  t-001 策略文件 sha256 前后一致 = true
  enforcer 对象指针：t-001 0x3a611d846180 / t-002 0x3a611d846300；重载前后仍是同一对象 = true
  PASS want=true  got=true  重载后 t-002 carol 退款生效               新增行只在 t-002 快照
  PASS want=true  got=true  重载后 t-001 alice 退款不变               t-001 未被重载
  PASS want=false got=false t-002 新授权未漏进 t-001                 t-001 report:export 仍拒绝
  内存里 enforcer 个数仍 = 2；策略总条数 = 20（t-001 未增，t-002 +1）

== ③ 命名空间隔离与“一份快照 vs N 份快照”
  - 每个 Enforcer 只加载一个租户的 CSV：t-001 与 t-002 的 g 行互不可见，
    t-002 新增 p 行不会出现在 t-001 的 GetPolicy() 里。
  - 路由层先校验 dom == enforcer 租户。只靠 matcher 的 r.dom == p.dom 不够：
    请求进错 enforcer 时，false 是碰巧，不是隔离。
  - 一份快照（单 enforcer + dom）：省内存、一次加载；代价是每次判定扫全部租户策略，
    租户越多单次越慢，且所有租户共享同一个重载失败面。
  - N 份快照（本示例）：判定只看本租户，故障/重载互不影响；代价是内存 ×N、
    加载和热更新 ×N，租户上千时连接池、版本号对账、导出任务都会变成运维负担。

全部断言通过（PASS）

== 隔离验证后，导出文件应保持原样（热更新只改临时副本）
  ✅ policy-t-001.csv 未被 go run 修改
  ✅ policy-t-002.csv 未被 go run 修改

全部通过
```

> 注：`0x3a611d846180` / `0x3a611d846300` 是本次运行的内存地址，每次运行不同；其余行可复现。`v-xxxxxxxx` 是内存策略内容的 SHA-256 前 8 位，不是数据库版本号。

## 3. 每个租户策略条数

| 租户 | `role_permission`（p 行） | `user_role`（g 行） | 合计 |
|---|---:|---:|---:|
| t-001 | 8 | 3 | 11 |
| t-002 | 5 | 3 | 8 |
| **合计** | **13** | **6** | **19** |

两租户策略故意不一致：t-002 manager 只有 `order:read` / `order:update`，没有 `order:refund`；t-002 没有 `finance` 角色；`report:export` 是全局权限码，只有 t-002 的 admin 授出。

## 4. 四条判定结果

| # | 租户 | 主体 | 请求域 | 对象/动作 | 结果 | 含义 |
|---|---|---|---|---|---|---|
| 1 | t-001 | u-alice | t-001 | order:refund | `true` | 租户内 manager 的退款授权生效 |
| 2 | t-002 | u-carol | t-002 | order:refund | `false` | 同名 manager 在 t-002 没有退款（策略差异真实生效） |
| 3 | t-001 | u-alice | **t-002** | order:refund | `false` | 路由层发现域 ≠ enforcer 租户，直接拒绝，不进判定 |
| 4 | t-002 | u-alice | t-002 | order:read | `false` | t-002 分片里没有 alice 的 g 行，主体跨租户不可见 |

补充四条：t-002 carol `order:update` = `true`；t-001 alice `invoice:read` = `false`；t-001 frank `report:export` = `false`；t-002 erin `report:export` = `true`。八条断言全部 PASS。

## 5. 热更新隔离证据

操作：只向 **t-002 的策略副本**追加 `p, manager, t-002, order, refund`，只调用 `t-002.e.LoadPolicy()`。

| 指标 | t-001 | t-002 |
|---|---|---|
| 重载前策略条数 / 版本 | 11 / `v-743b68a1` | 8 / `v-27a39edc` |
| 重载后策略条数 / 版本 | 11 / `v-743b68a1`（不变） | 9 / `v-09635d8e`（+1，变了） |
| 文件 sha256 | 前后一致 = true | 被追加（临时副本） |
| 判定 | alice 退款 `true`、bob 退款 `false`、frank `report:export` `false` | carol 退款 `false → true` |

- 重载前未调用 `LoadPolicy()` 时，t-002 的 carol 退款仍是 `false` —— 旧快照窗口真实存在，且只存在于 t-002。
- `LoadPolicy()` 是原地替换：t-001/t-002 的 `*casbin.Enforcer` 指针前后相同，内存里始终 **2** 个 enforcer。
- t-002 新加的 `manager` 退款没有漏进 t-001：t-001 上 bob 退款仍 `false`、frank 的 `report:export` 仍 `false`，t-001 版本与条数均不变。

## 6. 与正文“域写死 t-001，只覆盖单租户”的对应关系

正文「可抄：模型文件与从策略表导出的策略」给出的导出输出里，`p` 行域全是 `t-001`，`g` 行却出现 `u-carol / t-002`，并明确标注“这份导出只覆盖单租户”。本报告逐项对应：

| 正文边界 | 本目录的替换/验证 |
|---|---|
| 导出脚本把域写死 `t-001` | `role_permission.tenant_id` 进主键，导出按 `tenant_id` 过滤，域列写该租户 ID；`bash export-policy.sh t-001` 也支持 |
| 只有一份 `policy.csv`、一个 enforcer | 每租户一个 `policy-<tenant>.csv`、一个 `*casbin.Enforcer`（`map[string]*casbin.Enforcer`） |
| 多租户只靠 matcher 的 `r.dom == p.dom` | 路由层先校验 `dom == enforcer 所属租户`，不一致直接拒绝，不进 `Enforce` |
| 跨租户“恰好 false”无法区分 | 用例 3 输出“路由层短路”而不是“判定 false”；用例 4 证明主体在另一租户不可见 |
| 热更新只演示单租户 | 只重载 t-002，打印两侧条数/版本，证明 t-001 快照不变 |
| 角色是否租户私有未讨论 | `role` 主键 `(tenant_id, id)`、复合外键禁止跨租户继承；`permission` 全局，理由与代价写进 README |

没有改动 `sql/`、`prod/` 与 `v2/**.md` 的任何文件。

## 7. 未验证项（如实标注）

- **租户数上千的元数据开销**：本示例只有 2 个租户、19 条策略。enforcer 数量、内存、启动加载时间、`LoadPolicy` 总耗时、按租户版本号对账的成本都**没有压测**，不能把 N=2 的结论外推到 1000。
- **Redis 分片**：没有实现“策略按租户分片存 Redis、各 PDP 按租户拉取”的链路；缓存一致性、过期、故障转移、双缓冲切换均未验证。
- **MySQL adapter**：只在 SQLite 3.43.2 上验证；MySQL 的复合主键、复合外键、触发器（`user_role_tenant_guard`）语义未验证。
- **跨节点通知与灰度**：`main.go` 是单进程、手工 `LoadPolicy()`；没有验证通知丢失、周期对账、按租户灰度发布。
- **真实网络与服务化延迟**：没有重跑 HTTP/服务化 benchmark；README 引用的 70.6µs 来自正文 `prod/` 的本机回环，本目录未重复测量。
- **租户自定义权限码**：`permission` 全局是当前设计；若允许租户自定义权限，需要改成 `(tenant_id, code)` 或可空租户列，本示例未实现、未验证。

## 8. 复跑清单

| 命令 | 期望 |
|---|---|
| `bash export-policy.sh` | 生成两个 CSV，分别 11 / 8 行（含 2 行注释），域列是对应租户 |
| `bash export-policy.sh t-001` | 只生成 `policy-t-001.csv` |
| `go run .` | 8 条判定全 PASS，热更新隔离数字如上，最后打印 `全部断言通过（PASS）` |
| `bash verify.sh` | 两次导出一致、4 条约束反例、8 条判定全 PASS、导出文件未被修改，最后打印 `全部通过`，退出码 0 |
