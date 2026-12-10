# 49.3 多租户策略分片：按租户导出 + 每租户独立 Enforcer

[49.3 权限中心与权限矩阵](../../../../v2/L4-组件与技术/49-身份与访问管理/49.3-权限中心与权限矩阵.md) 生产版的补例。

正文的导出脚本把域写死成 `t-001`，`policy.csv` 里却混进了 `g, u-carol, finance, t-002` —— 这份导出只覆盖单租户。本目录把域变成**数据**：策略表带 `tenant_id`，导出按租户分文件，进程内每个租户一个独立 `casbin.Enforcer`，路由层先校验“请求域 == enforcer 所属租户”。

真实组件：casbin **v2.107.0**、Go 1.27.1、SQLite 3.43.2，macOS arm64。`model.conf` 与 `prod/model.conf` 完全一致（`r = sub, dom, obj, act`）。

## 1. 数据模型：role 按租户私有，permission 全局

| 表 | 主键 | 租户归属 | 判断 |
|---|---|---|---|
| `tenant` | `tenant_id` | — | 租户目录，导出列表从这张表读，新增租户不改脚本 |
| `account` | `uid` | `tenant_id` | 主体归属 |
| `role` | `(tenant_id, id)` | 租户私有 | 两个租户可以都有 `manager`，但是两行；`parent` 用复合外键，继承不能跨租户 |
| `permission` | `code` | **全局** | 权限码是代码、日志、审计共用的词汇表，不按租户切 |
| `role_permission` | `(tenant_id, role_id, code)` | `tenant_id` | 策略行，租户进主键 |
| `user_role` | `(uid, role_id, tenant_id)` | `tenant_id` | 授权关系，租户进主键 |

为什么这样切：

- **`role` 必须按租户私有。** 同名 `manager` 在不同租户的授权可以不一样（本示例 t-002 的 manager 就没有 `order:refund`）；如果 role 全局唯一，改一个租户的经理权限会波及所有租户。角色继承也必须是租户内的，复合外键 `(tenant_id, parent) REFERENCES role(tenant_id, id)` 把跨租户继承直接拦成外键错误。
- **`permission` 保持全局。** 权限码不是租户资产，是产品定义的词汇表：同一个 `order:refund` 在 t-001 和 t-002 必须指同一件事，否则审计、报表、跨租户对比都失去共同维度。租户只决定“授不授”，不决定“有没有这个码”。
- **代价要写清楚：** 全局 `permission` 意味着租户自定义权限会污染全局词表，需要 review 或加 `tenant_id` 可空列（内置码为 NULL、自定义码带租户）做折中。本示例没有做自定义权限，只验证了“全局码、按租户授权”这条主线。
- **复合外键 + 触发器两层。** `role_permission` 的 `(tenant_id, role_id)` 外键保证角色属于该租户；但 `user_role` 的外键拦不住“把 t-001 的用户授到 t-002 的角色”（因为该角色在 t-002 存在），所以补了 `user_role_tenant_guard` 触发器比对 `account.tenant_id`，实测报 `tenant mismatch`。

`role_permission` 的 `PRIMARY KEY (tenant_id, role_id, code)` 表示“同一租户的同一角色对同一权限只给一个范围”；`user_role` 的 `PRIMARY KEY (uid, role_id, tenant_id)` 里租户必须在主键中，否则同一用户在两个租户的授权会互相覆盖。

## 2. 跑法

```bash
cd tools/examples/49.3-permission-center/tenants

bash export-policy.sh          # 导出 tenant 表里的全部租户 → policy-t-001.csv、policy-t-002.csv
bash export-policy.sh t-001    # 只导一个租户（命令行参数）
go run .                       # 加载全部 policy-*.csv，跑判定 + 路由 + 热更新隔离

bash verify.sh                 # 从零建库、导出两次比对、约束验证、go run、复查导出文件
```

`verify.sh` 在 `/tmp/luban-49.3-tenants/` 下建库和导出，不改本目录的 CSV；`go run .` 会把策略复制到临时目录再做热更新实验。因此两条命令都可以反复跑，幂等。

环境变量（与正文一致）：

```bash
export GOFLAGS=-mod=mod
export GOMODCACHE=/Users/shgopher/Desktop/family/luban/.cache/gomod
export GOCACHE=/Users/shgopher/Desktop/family/luban/.cache/gocache
```

`verify.sh` 已按仓库根目录自动设置后两个缓存路径，不设也能跑。

## 3. 真实输出

### 3.1 按租户导出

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

域列是该租户 ID，不再写死。`t-002` 的 manager 只有 `read` / `update`，没有 `refund`；`report:export` 是全局权限码，但只有 t-002 授出。

### 3.2 `go run .`

```text
== ⓪ 加载租户分片（每租户一个独立 Enforcer）
模型：model.conf（r = sub, dom, obj, act；g = _, _, _）
策略目录：.（已复制到临时副本，热更新只改副本）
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
```

`v-xxxxxxxx` 是**内存策略内容**的 SHA-256 前 8 位（`p` 行 + `g` 行），不是数据库版本号。指针地址每次运行不同，其余输出可复现。

### 3.3 `verify.sh`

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

（中间是 3.2 的完整 go run 输出）

== 隔离验证后，导出文件应保持原样（热更新只改临时副本）
  ✅ policy-t-001.csv 未被 go run 修改
  ✅ policy-t-002.csv 未被 go run 修改

全部通过
```

## 4. 四条判定分别证明什么

| 用例 | 结果 | 证明 |
|---|---|---|
| t-001 / u-alice / order:refund | `true` | 租户内正常授权：manager 的 `order:refund / dept` 生效 |
| t-002 / u-carol / order:refund | `false` | 同名角色不同授权：t-002 manager 没这条策略 |
| t-001 / u-alice / 域=t-002 | `false` | 路由层拒绝：请求域与 enforcer 租户不一致，不进 `Enforce` |
| t-002 / u-alice / order:read | `false` | 主体跨租户不可见：t-002 的策略文件里没有 alice 的 `g` 行 |

第三条不是“casbin 算出来 false”，而是**在进 casbin 之前就被路由拒绝**。这个区别很重要：如果只有 `r.dom == p.dom`，把请求送错 enforcer 时可能碰巧 false，也可能因为策略里真有同域的行而放行。

## 5. 热更新隔离证据

只改 `policy-t-002.csv`（临时副本）并调用 `t-002` 的 `LoadPolicy()`：

- t-001 策略条数 `11 → 11`，版本 `v-743b68a1 → v-743b68a1`，文件 sha256 不变；
- t-002 策略条数 `8 → 9`，版本 `v-27a39edc → v-09635d8e`，`carol` 退款 `false → true`；
- t-001 的 `alice` 退款仍 `true`、`bob` 退款仍 `false`、`frank` 的 `report:export` 仍 `false`；
- enforcer 对象指针前后一致（`LoadPolicy` 原地替换策略，不是新建 enforcer），内存里仍是 **2** 个 enforcer。

这同时说明两件事：热更新是**按 enforcer 粒度**的，一个租户重载不会重建其他租户的快照；但“只重载一个租户”这件事必须由调用方保证——casbin 不会替你路由通知，生产上仍需要按租户的版本号与通知链路。

## 6. 分片方案对比

| 方案 | 做法 | 适用条件 | 代价 | 本示例证据 |
|---|---|---|---|---|
| **单 enforcer + dom** | 所有租户策略进一份 CSV，一个 `Enforcer`，`dom` 列区分租户 | 租户数少（几十以内）、策略总量小、运维只想维护一条重载链路 | 每次判定扫全部租户策略，租户越多单次越慢；一个坏策略/一次重载失败影响所有租户；隔离完全依赖 matcher 写对 | 正文 `prod/` 的单租户导出就是这条路，域还是写死的 |
| **每租户 enforcer**（本目录） | 每租户一份 CSV，`map[tenant]*Enforcer`，路由先校验域 | 租户数几十到几百、需要租户级故障隔离、单租户策略热更新 | 内存 ×N（每份策略 + 索引）、加载/重载 ×N、进程内要维护租户到 enforcer 的路由与生命周期；租户上千时对账和连接管理变重 | 2 个租户 → 2 个 enforcer、19 条策略；t-002 重载后 t-001 版本/条数不变 |
| **每租户独立服务** | 每租户（或每批租户）一个 PDP 服务/实例，各自连自己的策略库 | 强隔离/合规（数据驻留）、租户 SLA 不同、单租户策略量极大 | 部署与连接数 ×N；每次判定一次网络往返（正文实测本机回环 70.6µs vs 进程内 3.6µs，约 19.5 倍，跨可用区再加 0.3–1ms）；必须配本地快照缓存与 fail-open/fail-close 分级 | 本目录未验证，见第 7 节 |

差异的具体数字：本示例 N=2 时，每租户 enforcer 的额外成本是“多一个 enforcer 对象 + 多一次 `LoadPolicy` 的作用域”，策略总量 19 条，内存可忽略；真正变重的是 **N 增长后**——1000 个租户就是 1000 份策略快照、1000 条导出/通知链路，而单 enforcer 是 1 份快照但每次判定在 1000 个租户的策略上匹配。两条路的拐点取决于“单租户策略量 × 租户数”和“变更频率”，不是固定的租户数阈值。

## 7. 与正文的对应、未验证项

正文的边界原话是“域写死 `t-001`，这份导出只覆盖单租户”。本目录用同一张 `role_permission` 表加 `tenant_id`、按租户导出、每租户 enforcer，把这句话覆盖掉；正文「可抄」一节的导出输出仍保留单租户版本，作为对照。

**已实测：** 两租户建库与导出、四类跨租户拒绝、`LoadPolicy` 只影响目标租户、导出与验证幂等、复合外键/触发器/CHECK 四类约束。

**未验证（不要当成已验证）：**

- 租户数上百/上千时的元数据开销：enforcer 数量、内存、加载时间、版本号对账成本都没有压测；本示例只有 2 个租户。
- Redis/分布式分片：没有实现“策略分片存 Redis、各 PDP 按租户拉取”的链路，也没验证缓存一致性与故障转移。
- MySQL adapter：只在 SQLite 3.43.2 上跑过；MySQL 的复合主键、外键、触发器语义未验证。
- 真实多副本下的通知丢失、双缓冲切换、按租户灰度：`main.go` 只演示单进程内 `LoadPolicy()` 的隔离，没有跨节点协调。
- 真实网络延迟与服务化：第 6 节引用的 70.6µs 是正文 `prod/` 的本机回环数字，本目录没有重复测。
