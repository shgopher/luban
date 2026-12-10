# 49.3-permission-center/iga：真实身份源（Keycloak）组变更 → 授权回收

[49.3 权限中心与权限矩阵](../../../../v2/L4-组件与技术/49-身份与访问管理/49.3-权限中心与权限矩阵.md) 的 IGA 对接示例：真实 Keycloak 25.0.6 当身份源，Go 写的同步器把“组 → 成员”落成策略库的 `user_role` 行；成员被移出组后，下一次同步删除授权行并写 `permission_audit(action=revoke)`，判定从 `true` 变成 `false`。

> **边界先写在前面：** Keycloak 是身份源 / 组管理（IGA 的 provisioning 侧），**不是** SailPoint、Okta Identity Governance 那类商业 IGA。本示例能支撑的结论只有一句：“与真实身份源对接，组变更驱动授权回收，已实测。”它**没有**验证审批流、SCIM 2.0、SAML 属性映射，也没有验证商业 IGA 的 recertification。

## 1. 验证了什么、没验证什么

| 已验证（本目录有真实输出） | 未验证（正文不能顺带声称） |
|---|---|
| Keycloak 25.0.6 admin REST：realm / confidential client / service account / 用户 / 组 / 组成员 | 商业 IGA（SailPoint、Okta IG）的申请-审批-授予流程 |
| `client_credentials` 拿 token，拉 `groups` + `groups/{id}/members` | SCIM 2.0 协议对接（本示例走 Keycloak 私有 admin REST） |
| 组变更 → `user_role` 新增 / 删除 → `permission_audit` grant / revoke | SAML / OIDC 属性到权限的映射（本示例只映射组名） |
| 回收后判定 `alice 退本部门单` 从 `true` 变 `false`，加回后恢复 | 90 天未命中权限回收（`permission_hit` 聚合，本例不统计命中） |
| 同步幂等：重复跑新增 / 回收都为 0；手工授权不被覆盖 | 组嵌套 / 多租户 / 分页超过 1000 的规模；webhook 增量事件 |

## 2. 前置

- macOS arm64 / Linux 均可，实测 macOS 15.6 + Apple M1。
- **Java 21**（Keycloak 25 要求 17+，实测 `openjdk 21.0.11`）。
- Go 1.21+（实测 go1.27.1），只用标准库，无第三方依赖。
- `python3`（解析 JSON）、`sqlite3`（实测 3.43.2，`sqlite3 -json` 需要 3.33+）、`unzip` 与 `lsof`（macOS 自带）。
- 首次运行需要网络下载 **Keycloak 25.0.6**（约 140MB，GitHub release）；之后复用 `.cache/keycloak-25.0.6`。
- 端口 **18088** 空闲。脚本只删自己建的 `luban49` realm，但仍是**一次性 demo 实例**，别指向有数据的 Keycloak。

Keycloak 25.0.6 压缩包 SHA256（脚本会校验）：

```text
cfec876e5f3c1849756ce2d4327c708ddc6e24a86ab939a69787f19b503d8e36
```

## 3. 跑法

```bash
cd tools/examples/49.3-permission-center/iga
bash verify.sh        # 全链路：起 Keycloak → 建身份源 → a/b/c 三步 → 证据表
```

`verify.sh` 会自动调用 `setup.sh`：复用或下载 Keycloak、删除并重建 `luban49` realm、建 `perm-sync` client、`alice` / `bob`、`manager` / `finance` 组及初始成员关系。跑完屏幕输出同时写进 `verify.out`（每次覆盖），curl 证据另存 `curl-evidence.tsv`。

也可以分步跑：

```bash
bash setup.sh                       # 只准备身份源（幂等，先删 realm 再建）
go run ./sync                       # 同步一次，打印差异 + 判定
go run ./sync -decide-only          # 只按库里 user_role 判定，不连 Keycloak
kill "$(cat ../../../../.cache/49.3-iga/keycloak.pid)"   # 停 Keycloak
```

环境变量（都有默认值）：`KEYCLOAK_URL`（默认 `http://127.0.0.1:18088`）、`KEYCLOAK_ADMIN` / `KEYCLOAK_ADMIN_PASSWORD`（默认 `admin` / `admin`）、`REALM`（`luban49`）、`CLIENT`（`perm-sync`）、`CLIENT_SECRET`（`perm-sync-secret-49.3`）、`DB`（`permcenter.db`）。

从 Keycloak 停止状态跑 `verify.sh`，两次实测全程 **10.2s / 16.0s**（最近一次 11:29:38.1 → 11:29:54.1）：Keycloak 进程到 `/realms/master` 返回 200 用 **4.2s / 8.4s**，从就绪到 a 步开始 **4.5s / 5.6s**。首次解压后的第一次启动曾测到 **14.4s**；数字随系统负载波动，以 `verify.out` 为准。

## 4. 文件

| 文件 | 内容 |
|---|---|
| `setup.sh` | 下载 / 复用 Keycloak 25.0.6，18088 起 `start-dev`；admin REST 建 realm、confidential client `perm-sync`（service account）、只授 4 个读角色，建 alice / bob、manager / finance 并落成员关系；幂等 |
| `sync/main.go` | `client_credentials` 取 token → 拉组与成员 → 与库里 `keycloak:perm-sync` 管理的行做 diff → 增删 `user_role` + 写 `permission_audit` → 打印差异与判定 |
| `go.mod` | 独立模块，无外部依赖 |
| `verify.sh` | 一键复跑 a/b/c 三步并断言条数、审计、判定；记录每步 curl 状态码与真实时间 |
| `verify.out` | 最近一次 `verify.sh` 的完整真实输出（脚本每次覆盖） |
| `sync-idempotent.out` | 在 c 步之后再同步一次的幂等输出（0 新增 / 0 回收） |
| `curl-evidence.tsv` | 最近一次复跑的 curl 证据：时间、调用、HTTP 状态、耗时 |
| `REPORT-iga.md` | 结论、真实结果、与正文的对应关系、边界与建议改法 |

## 5. 实现要点

### 5.1 身份源侧（setup.sh）

- Keycloak 25.0.6 解压到仓库内 `.cache/keycloak-25.0.6`，日志和 PID 在 `.cache/49.3-iga/`；`start-dev` 默认用嵌入式 H2 文件库（数据在 `.cache/keycloak-25.0.6/data/`），只适合本机演示，**不能上生产**。
- `perm-sync` 是 confidential client，只开 `serviceAccountsEnabled`，关掉浏览器流和密码模式；service account 只授 `realm-management` 的 **4 个读角色**：`view-realm`、`view-users`、`query-users`、`query-groups`。
- 组成员关系（`PUT/DELETE /users/{id}/groups/{gid}`）由 **master admin** 完成，同步器自己**不能**改身份源——读写权限分离，避免“同步器自己造变更、自己回收”的假证据。
- 所有 curl 都带 `-w '%{http_code} %{time_total}'`，状态码进日志与 `curl-evidence.tsv`。realm 先删后建，重复跑不会累积脏数据。

### 5.2 同步器（sync/main.go）

1. `POST /realms/luban49/protocol/openid-connect/token`，`grant_type=client_credentials`，拿 service account token（实测 300s 过期）。
2. `GET /admin/realms/luban49/groups?briefRepresentation=true&max=1000`，只取顶层组；组名必须能在 `role` 表找到同名 `role_id`，否则跳过并打印（不猜映射）。
3. 逐组 `GET /groups/{id}/members`，得到期望集合 `(uid, role)`；`account` 表没登记的用户跳过并打印。
4. 从 `user_role` 读 `granted_by LIKE 'keycloak:%'` 的当前集合，与期望集合做差：新增插入 `granted_by='keycloak:perm-sync'`，移除 `DELETE` 同来源的行。
5. 每条新增写 `permission_audit(action=grant)`，每条回收写 `action=revoke`，`note` 带 `realm / group / client`；同一 `(uid, role, tenant)` 若已有手工授权，保留手工行、不静默改来源。
6. 输出同步前后条数、具体 `uid -> role`、审计行，然后做判定。

不做 webhook：每次全量拉取 + 对账，幂等；代价是**回收延迟 = 两次同步的间隔**，不是“组一变就立刻回收”。本示例在变更后立即同步，所以端到端只有一次同步的时间。

### 5.3 判定（`-decide-only`）

判定只查策略库，不依赖 Keycloak 在线：

```sql
SELECT ur.role_id, rp.scope
FROM user_role ur
JOIN role_permission rp ON rp.role_id = ur.role_id
JOIN permission p ON p.code = rp.code
JOIN account a ON a.uid = ur.uid
WHERE ur.uid = ? AND ur.tenant_id = ?
  AND p.code = 'order:refund' AND a.tenant_id = ?
  AND ((rp.scope IN ('dept','dept_sub') AND a.dept_id = ?)
       OR rp.scope IN ('tenant','global'))
```

`manager` 的 `order:refund` 是 `dept` 范围，alice 的 `dept_id='d-east'` 与资源部门一致，所以“退本部门单”为 `true`；移出 `manager` 组后 `user_role` 行为空，判定 `false`。这是 49.3 原理版 `decide` 的 SQL 版，**不是 casbin**。

## 6. 真实输出（2026-12-10 11:29，完整见 [verify.out](verify.out)）

初始同步：2 条授权、2 条 grant 审计。

```text
[2026-12-10T11:29:52+08:00] 同步开始：realm=luban49 client=perm-sync db=permcenter.db tenant=t-001
[2026-12-10T11:29:52+08:00] POST /realms/luban49/protocol/openid-connect/token  client_credentials  http=200 6.9ms  expires_in=300s  token=1382 字节
[2026-12-10T11:29:52+08:00] GET  /admin/realms/luban49/groups  http=200 12.3ms  groups=2
[2026-12-10T11:29:52+08:00] GET  /admin/realms/luban49/groups/97f03b5d/members  http=200 3.5ms  组=manager 成员=1
         成员：alice

同步前：user_role 0 条（其中 keycloak:perm-sync 管理 0 条，手工授权 0 条）
新增授权 2 条：
  + alice -> manager（granted_by=keycloak:perm-sync, granted_at=2026-12-10T11:29:52+08:00）
  + bob -> finance（granted_by=keycloak:perm-sync, granted_at=2026-12-10T11:29:52+08:00）
回收授权 0 条
同步后：user_role 2 条（其中 keycloak:perm-sync 管理 2 条）
本次写入 permission_audit 2 条：
  #1 grant  subject=alice  code=role:manager
  #2 grant  subject=bob    code=role:finance

判定：alice 当前角色 [manager]（来源：t-001）
判定结果：true —— alice 能否对部门 d-east 的资源执行 order:refund（租户 t-001）
  命中：role=manager scope=dept
```

移除 alice 的 `manager` 组（admin API 返回 204，耗时 11.4ms），再同步：回收 1 条，写 1 条 revoke 审计，判定 `false`。

```text
[2026-12-10T11:29:53.108] DELETE /admin/realms/luban49/users/57f28412-.../groups/97f03b5d-... http=204 0.011s
✅ 移出组成员 HTTP 状态：204
[2026-12-10T11:29:53+08:00] GET  /admin/realms/luban49/groups/97f03b5d/members  http=200 3.6ms  组=manager 成员=0

同步前：user_role 2 条（其中 keycloak:perm-sync 管理 2 条，手工授权 0 条）
新增授权 0 条
回收授权 1 条：
  - alice -> manager（删除 user_role 行并写 permission_audit action=revoke）
同步后：user_role 1 条（其中 keycloak:perm-sync 管理 1 条）
本次写入 permission_audit 1 条：
  #3 revoke subject=alice  code=role:manager     note=source=keycloak realm=luban49 group removed; group=manager client=perm-sync
判定：alice 当前角色 []（来源：t-001）
判定结果：false —— alice 能否对部门 d-east 的资源执行 order:refund（租户 t-001）
  理由：user_role 中没有 alice 的任何授权行
```

加回 `manager` 组（204，7.2ms），再同步：恢复 1 条授权，判定 `true`。

```text
[2026-12-10T11:29:53.464] PUT /admin/realms/luban49/users/57f28412-.../groups/97f03b5d-... http=204 0.006s
同步前：user_role 1 条（其中 keycloak:perm-sync 管理 1 条，手工授权 0 条）
新增授权 1 条：
  + alice -> manager（granted_by=keycloak:perm-sync, granted_at=2026-12-10T11:29:53+08:00）
同步后：user_role 2 条（其中 keycloak:perm-sync 管理 2 条）
判定结果：true —— alice 能否对部门 d-east 的资源执行 order:refund（租户 t-001）
  命中：role=manager scope=dept
```

最终 `permission_audit` 4 行：3 条 grant、1 条 revoke；`revoke` 没有因为“加回”被删除，审计是追加式。

## 7. 复跑清单

| 命令 | 真实结果 |
|---|---|
| `bash verify.sh` | 全链路通过；初始 2 条 → 移除后 1 条 + 1 条 revoke → 加回后 2 条；判定 `true → false → true`；退出码 0 |
| `go run ./sync`（连跑两次） | 第二次“新增 0 条 / 回收 0 条”，`user_role` 仍 2 条 |
| `go run ./sync -decide-only` | 不连 Keycloak，仅按库输出当前角色与 `true/false` |
| `bash setup.sh`（重复跑） | 删除旧 realm 再建，成员关系回到 alice∈manager、bob∈finance |

## 8. 边界

- **不是商业 IGA。** Keycloak 只做身份源与组管理，相当于 IGA 的 provisioning 输入；审批、复核（recertification）、职责分离（SoD）都不在 Keycloak 里，本示例也没建。
- **未验 SCIM 2.0。** 同步走的是 Keycloak admin REST（`/admin/realms/.../groups`），不是 SCIM 的 `/Groups` / `/Users`；换 IdP 要重写适配层。
- **未验审批流。** 没有申请单、审批人、有效期；`granted_by` 只记 `keycloak:perm-sync`，`expire_at` 全为 `NULL`（永久授权）。
- **未验 SAML 属性映射。** 只按组名映射角色，没验 SAML assertion 的 attribute / group claim 怎么落到 `user_role`。
- **不是“未使用权限回收”。** 正文的四件事里，“未使用权限回收”靠 `permission_hit` 90 天零命中做证据；本例是“身份源组变更触发的回收”，触发源不同。两者可以并存，但不能互相替代。
- **单机、全量、非实时。** 单 SQLite 文件、每次全量拉取、无 webhook；组多 / 成员多时要分页、增量事件与失败重试。回收延迟等于同步周期。
- **只同步顶层组、单租户。** 子组、跨租户、`account` 表之外的用户都不处理；`dept_id` 来自种子数据，不是 Keycloak 属性。
- **判定是 SQL join 简化版。** 没有 casbin 的 `effect` / `matcher` / 条件表达式，也没有缓存与热更新。
- **凭据是 demo 级。** `admin/admin`、client secret 明文写在脚本与命令行里；生产要走 secret manager、TLS、最小权限和轮换。
- **Keycloak 是 `start-dev` + 嵌入式 H2 文件库。** 数据落在 `.cache/keycloak-25.0.6/data/`，脚本靠“先删 realm 再建”保证幂等；但并发、备份、升级都不适合生产，生产要 `start` + PostgreSQL + hostname/TLS 配置。

## 9. 和正文「权限治理：矩阵之外的四件事」（IGA / 未使用权限回收）的对应

正文那张治理表把 IGA 写成“申请-审批-授予-回收”，本例只覆盖**授予-回收**这一段，而且回收的触发源是**身份源组变更**，不是审批单，也不是 90 天未命中：

| 正文机制 | 本例对应 | 证据 |
|---|---|---|
| 申请-审批-授予-回收（IGA） | 只做“授予 / 回收”：组在 → `user_role` 在，组没了 → 行删 + `revoke` 审计 | `verify.out` 的 a / b / c 三步 |
| 授权变更留痕 | `permission_audit` 追加 4 行（3 grant + 1 revoke），`note` 带 realm / group / client | 第 6 节审计输出 |
| 未使用权限回收 | **不覆盖**：本例不看 `permission_hit`，只证明“人离开组后权限会被收走” | 边界「不是未使用权限回收」 |
| 定期复核（recertification） | **不覆盖**：没有 owner 勾选、没有审批单号、没有过期时间 | 边界「未验审批流」 |
| 数据范围 `scope` | `manager` 的 `order:refund` 是 `dept`，判定时比对 `account.dept_id` 与资源部门 | 5.3 的 SQL 与输出 |

一句话写法：**“我们把 Keycloak 的组变更接进了策略库：成员被移出组后，下一次同步会删除 `user_role` 行并写 `permission_audit(action=revoke)`，判定随即从 true 变 false。审批流、SCIM、SAML 属性映射仍未验证。”**
