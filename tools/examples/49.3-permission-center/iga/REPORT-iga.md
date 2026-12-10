# 49.3 权限中心 · 真实身份源（Keycloak）对接 → 授权回收 · 实测报告

- 日期：2026-12-10（Asia/Shanghai）
- 环境：macOS 15.6 / Apple M1（arm64）、Java 21.0.11、Go 1.27.1、sqlite3 3.43.2、python3
- 被测组件：Keycloak **25.0.6**（`start-dev`，端口 **18088**，嵌入式 H2 文件库）+ `sync/main.go` + SQLite 策略库
- 代码与脚本：`tools/examples/49.3-permission-center/iga/`
- 真实输出：[verify.out](verify.out)（完整 210 行）、[sync-idempotent.out](sync-idempotent.out)、[curl-evidence.tsv](curl-evidence.tsv)

## 1. 结论

已实测“**真实身份源 → 组同步 → 授权回收 → 判定翻转**”这条链路：

1. Keycloak 25.0.6 建 realm `luban49`、confidential client `perm-sync`（service account）、用户 `alice` / `bob`、组 `manager` / `finance`；
2. Go 同步器用 `client_credentials` 拿 token，拉组与组成员，初始落 2 条 `user_role`（alice→manager、bob→finance）；
3. 通过 admin REST 把 alice 移出 `manager` 组后，下一次同步删除对应 `user_role` 行、写 1 条 `permission_audit(action=revoke)`，判定从 `true` 变为 `false`；
4. 把 alice 加回 `manager` 组后，下一次同步恢复授权行，判定回到 `true`；
5. 重复同步是幂等的（新增 0、回收 0），且同步器只动 `granted_by='keycloak:perm-sync'` 的行。

可以直接写进正文的边界是：

> **已与真实身份源（Keycloak 25.0.6）对接，验证了组变更驱动的授权回收；未引入商业 IGA（SailPoint / Okta Identity Governance），因此其申请-审批、recertification、SCIM 2.0 与 SAML 属性映射均未验证。**

Keycloak 在这里是身份源 / 组管理（IGA 的 provisioning 侧），不是商业 IGA 本身。

## 2. 实验设置

| 项 | 值 |
|---|---|
| Keycloak | 25.0.6，官方 zip，SHA256 `cfec876e…3d8e36`（`setup.sh` 校验） |
| 启动方式 | `kc.sh start-dev --http-port 18088`，日志 `.cache/49.3-iga/keycloak.log` |
| realm / client | `luban49` / `perm-sync`（confidential，`serviceAccountsEnabled=true`） |
| service account 角色 | `realm-management` 的 `view-realm`、`view-users`、`query-users`、`query-groups`（只读 4 个） |
| 改组成员用的凭据 | master realm 的 `admin-cli` 密码模式 token，与同步器的 service account 分离 |
| 用户 / 组 | `alice ∈ manager`、`bob ∈ finance`（初始） |
| 策略库 | SQLite `permcenter.db`，`user_role` / `permission_audit` 与 49.3 `sql/schema.sql` 同构（子集） |
| 判定样例 | alice 对部门 `d-east`、租户 `t-001` 的订单执行 `order:refund`（本部门单退款） |

冷启动（Keycloak 进程处于停止状态）跑 `verify.sh` 两次：全程 **10.2s / 16.0s**（最近一次 11:29:38.1 → 11:29:54.1），Keycloak 到 `/realms/master` 返回 200 用 **4.2s / 8.4s**（最近一次 11:29:38.195 → 11:29:46.634），从就绪到 a 步开始 **4.5s / 5.6s**。首次解压后的第一次启动曾测到 **14.4s**（11:23:14.7 → 11:23:29.0）；数字随磁盘/负载波动，以 `verify.out` 为准。

## 3. 三步真实结果

| 步骤 | 真实时间 | 动作 / HTTP | `user_role` | `permission_audit` | 判定 |
|---|---|---|---|---|---|
| a 初始同步 | 11:29:52.2 | `client_credentials` token 200（6.9ms）；groups 200（12.3ms） | 2 条：alice→manager、bob→finance | 2 条 grant | `true` |
| b 移出 manager | 11:29:53.108 | `DELETE /users/{alice}/groups/{manager}` **204**（11.4ms） | 1 条：bob→finance | 新增 1 条 revoke | `false` |
| c 加回 manager | 11:29:53.464 | `PUT /users/{alice}/groups/{manager}` **204**（7.2ms） | 2 条：alice→manager、bob→finance | 累计 3 grant + 1 revoke | `true` |

同步器内部的 Keycloak 调用（本机回环）：token 5.9–7.9ms，组列表 2.6–12.3ms，组成员 3.5–5.6ms，全部 HTTP 200。一次同步（不含 `go run` 启动）约 **17–30ms**。

### 3.1 初始同步（a）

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

### 3.2 移出组 → 回收（b）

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

### 3.3 加回组 → 恢复（c）

```text
[2026-12-10T11:29:53.464] PUT /admin/realms/luban49/users/57f28412-.../groups/97f03b5d-... http=204 0.006s
✅ 加回组成员 HTTP 状态：204

同步前：user_role 1 条（其中 keycloak:perm-sync 管理 1 条，手工授权 0 条）
新增授权 1 条：
  + alice -> manager（granted_by=keycloak:perm-sync, granted_at=2026-12-10T11:29:53+08:00）
回收授权 0 条
同步后：user_role 2 条（其中 keycloak:perm-sync 管理 2 条）

判定：alice 当前角色 [manager]（来源：t-001）
判定结果：true —— alice 能否对部门 d-east 的资源执行 order:refund（租户 t-001）
  命中：role=manager scope=dept
```

最终 `permission_audit` 4 行：`#1 grant alice`、`#2 grant bob`、`#3 revoke alice`、`#4 grant alice`。**revoke 行不会因为加回而消失**，审计是追加式。

### 3.4 幂等复跑

2026-12-10 11:30:04 在 c 步之后再跑一次 `go run ./sync`：[sync-idempotent.out](sync-idempotent.out)

```text
同步前：user_role 2 条（其中 keycloak:perm-sync 管理 2 条，手工授权 0 条）
新增授权 0 条
回收授权 0 条
同步后：user_role 2 条（其中 keycloak:perm-sync 管理 2 条）
判定结果：true —— alice 能否对部门 d-east 的资源执行 order:refund（租户 t-001）
```

## 4. curl 证据

完整 28 行见 [curl-evidence.tsv](curl-evidence.tsv)，关键 6 行（本次从停止状态复跑）：

```text
2026-12-10T11:29:51.284  PUT /admin/realms/luban49/users/57f28412-519e-462f-8a4b-3bd1f32982ff/groups/97f03b5d-b6d7-447c-8c34-a7e8f3597552   204  0.009895
2026-12-10T11:29:51.357  PUT /admin/realms/luban49/users/dac04a37-96fd-47cb-a333-e4762c57f3b8/groups/632a9ae5-b97a-4bb9-a59d-4607982ca1da   204  0.007149
2026-12-10T11:29:51.901  POST /realms/master/protocol/openid-connect/token (admin-cli)                                                    200  0.041980
2026-12-10T11:29:52.008  POST /realms/luban49/protocol/openid-connect/token (client_credentials)                                          200  0.021118
2026-12-10T11:29:53.129  DELETE /admin/realms/luban49/users/57f28412-519e-462f-8a4b-3bd1f32982ff/groups/97f03b5d-b6d7-447c-8c34-a7e8f3597552 204  0.011411
2026-12-10T11:29:53.526  PUT /admin/realms/luban49/users/57f28412-519e-462f-8a4b-3bd1f32982ff/groups/97f03b5d-b6d7-447c-8c34-a7e8f3597552    204  0.007174
```

状态码分布：`200 × 17`、`201 × 6`、`204 × 5`，无 4xx / 5xx。`setup.sh` 中的 realm / client / 用户 / 组创建全部 201，成员关系 PUT/DELETE 全部 204。

## 5. 适合写进正文的事实（带数字）

1. **真实身份源可跑通**：Keycloak 25.0.6（Java 21）从停止状态启动到 `/realms/master` 200 用 **4.2–8.4s**，realm + client + 2 用户 + 2 组 + 成员关系到 a 步开始 **4.5–5.6s**；从停机状态跑完整 `verify.sh` **10.2–16.0s**（首次解压后第一次启动曾测到 14.4s）。
2. **同步开销很小**：`client_credentials` token **5.9–7.9ms**，拉 2 个组 **2.6–12.3ms**，拉组成员 **3.5–5.6ms**（本机回环，非真实网络）；一次同步（不含进程启动）**17–30ms**。
3. **初始 2 条授权**：alice→manager、bob→finance，同时写 **2 条 grant 审计**；重复同步 **0 新增 / 0 回收**，幂等。
4. **组变更真的会回收**：`DELETE` 成员返回 **204（11.4ms）**，下一次同步删 1 条 `user_role`、写 **1 条 revoke 审计**，判定 `true → false`；从变更到回收完成在一次同步内。
5. **加回可恢复**：`PUT` 成员返回 **204（7.2ms）**，同步恢复 1 条授权，判定 `false → true`；审计累计 **3 grant + 1 revoke**，revoke 不被覆盖。
6. **权限分离**：同步器的 service account 只有 4 个只读 `realm-management` 角色；改组成员用独立的 master admin 凭据，避免“同步器自造变更、自证回收”。

## 6. 与正文「权限治理：矩阵之外的四件事」（IGA / 未使用权限回收）的对应

正文的治理表把 IGA 描述为“申请-审批-授予-回收”。本实验只补其中**授予-回收**的自动化证据，且触发源是“身份源组变更”：

| 正文概念 | 本报告证据 | 能声称 / 不能声称 |
|---|---|---|
| IGA 的授予 / 回收 | a/b/c 三步，`user_role` 2→1→2，`permission_audit` 追加 4 行 | 能：组变更驱动授权回收，已实测 |
| 审批（申请-审批） | 无审批单、无审批人、无有效期（`expire_at` 全 NULL） | **不能**：审批流未验 |
| 未使用权限回收 | 未统计 `permission_hit`，没有“90 天零命中”判定 | **不能**：这是另一种触发源（证据型回收），本例未覆盖 |
| 授权变更留痕 | `permission_audit` 的 revoke 行带 `source=keycloak realm=… group removed` | 能：回收可追溯到来源组 |
| 数据范围 `scope` | `manager.order:refund` 为 `dept`，判定时比对 alice 的 `dept_id` 与资源部门 | 能：scope 参与了判定，但只是 SQL join 简化版 |

因此正文里“未验真实 IGA 对接”这类说法应拆成两句：

- 已验证：**与真实身份源（Keycloak）对接、组变更驱动授权回收**；
- 仍未验证：**商业 IGA 的审批 / recertification、SCIM 2.0、SAML 属性映射、90 天未命中回收**。

建议把正文残留句改成：

> **残留：** 单机 SQLite + 进程内判定，未验分布式缓存一致性、MySQL / PostgreSQL 方言、商业 IGA（SailPoint / Okta Identity Governance）的申请-审批流与 SCIM 2.0；已用 Keycloak 25.0.6 验证真实身份源的组变更 → 授权回收（`tools/examples/49.3-permission-center/iga/`）。

## 7. 边界与未验清单

1. Keycloak 是**身份源 / 组管理**，不是商业 IGA；它没有审批、SoD、recertification。本示例也没有把这些流程补在策略库侧。
2. 走的是 Keycloak **admin REST**，不是 **SCIM 2.0**；换 Okta / Entra / SailPoint 需要重写适配层（拉组、拉成员、分页、错误语义都不同）。
3. 没有 **SAML 属性映射**：只按组名映射 `role.id`；组名与角色名同名的约定是硬编码的。
4. 不是 **90 天未使用权限回收**：没有 `permission_hit` 统计，回收触发源是“人离开组”，不是“权限长期未命中”。
5. **非实时**：全量拉取 + 对账，无 webhook；回收延迟等于同步周期。组 / 成员规模超过 `max=1000` 时要分页。
6. **单机 SQLite**：没有分布式锁、并发同步、多实例一致性；也没有重试 / 退避 / 告警。
7. **只处理顶层组、单租户**：子组不递归；`account.dept_id` 来自种子数据，不是 Keycloak 属性。
8. **判定是 SQL join 简化版**：没有 casbin 的 `effect` / `matcher` / 条件表达式，也没有缓存与热更新。
9. **凭据是 demo 级**：`admin/admin`、client secret 明文；生产要 secret manager、TLS、最小权限、轮换。
10. **Keycloak 运行在 `start-dev` + 嵌入式 H2 文件库**：数据留在 `.cache/keycloak-25.0.6/data/`，并发、备份、升级都不适合生产；生产需要 `start` + PostgreSQL + hostname/TLS。

## 8. 复跑

```bash
cd tools/examples/49.3-permission-center/iga
bash verify.sh
```

本次实测（退出码 0）：a 步 2 条授权、b 步 1 条 + 1 条 revoke、c 步 2 条；判定 `true → false → true`。脚本每次覆盖 [verify.out](verify.out) 与 [curl-evidence.tsv](curl-evidence.tsv)。
