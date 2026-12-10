# 49.1-account-model：三张表 + 一部状态机

[49.1 统一账号体系](../../../v2/L4-组件与技术/49-身份与访问管理/49.1-统一账号体系.md) 的配套示例：账号 / 登录标识 / 凭证三分，`identity.released_at` 处理号码回收，状态机写成数据并对账。

```bash
cd tools/examples/49.1-account-model
bash verify.sh          # SQLite 3.37+、Go 1.21+；没有 Go 也能跑到状态机之前
```

文件：

| 文件 | 内容 |
|---|---|
| `schema.sql` | 三张核心表 + 对账用 `hr_roster` 快照；`identity` 的部分唯一索引 |
| `seed.sql` | 6 个账号、8 条标识、6 份凭证、3 条 HR 花名册，覆盖六种待审计形态 |
| `audit.sql` | 六条对账查询，对账日固定 `2026-01-20` |
| `state.go` | 状态机：转移表 + 边上的副作用 + 结构检查 |
| `verify.sh` | 建库、跑查询、断言结果、验约束、跑状态机 |
| `keycloak/verify-keycloak.sh` | Keycloak 闭环：建 realm / client / 用户 → 登录 → 禁用 → 重试登录 |
| `keycloak/verify-revocation.sh` | 禁用、refresh、撤会话三种状态下的令牌行为 |
| `keycloak/verify-token-window.sh` | 同一枚 access token 在“本地验签”和“回查 userinfo”两种资源端下的对照 |
| `keycloak/jwt-local-check.go` | 只验签名 + `exp` 的最小资源端，用来暴露撤销窗口 |
| `kratos/kratos.yml` | Ory Kratos 最小配置（memory DSN、dev 模式） |
| `kratos/identity.schema.json` | 只含 email 的最小身份 schema |

示例输出（2026-12-09 本机 sqlite3 3.43.2 实跑，省略对齐空格）：

```text
① 已离职/禁用但仍有未吊销凭证
01H8B…B  staff  disabled  1

② 有在用标识但没有任何有效凭证
01H8D…D  pending  phone

③ pending 超过 7 天未激活
01H8D…D  2026-01-05T07:30:00Z  14

④ active 但 90 天没登录
01H8E…E  2025-08-15T21:09:00Z  157

⑤ 孤儿员工账号
01H8F…F  active

⑥ 漏开户
E003  active
```

状态机输出：`状态数 5，合法边 9 条`；`locked → deleted 合法吗： false`；`没有挂副作用的边： []`。

几个刻意保留的细节：

- **部分唯一索引** `WHERE released_at IS NULL`：在用的标识唯一，历史标识留痕。手机号被回收后可以给下一个人，但两行都在。MySQL 8.0 没有部分索引，见正文里的派生列做法。
- **`hr_roster`** 只是对账快照，生产上放独立库；正文讲"唯一权威源"时需要它来 join。
- **SQLite 的 `PRAGMA foreign_keys` 默认关闭**：`verify.sh` 专门演示了同一条 SQL 在开与不开 FK 时的两种结果。MySQL InnoDB 不需要这一步。

数字会漂的地方：只对账日（正文与 `audit.sql` 都写死 `2026-01-20`）。换日期要同时改 `audit.sql` 里的三处 `julianday('2026-01-20')`，否则 ③④ 的天数会变。

## MySQL 适配（26.7.0 实测）

`mysql/schema.sql` 是同一套模型的 MySQL 版：`TEXT` 换 `VARCHAR`，外键交给 InnoDB，部分唯一索引换成 `live_key` 派生列。

```bash
# 需要可用的 MySQL；示例用 root 直连
cd tools/examples/49.1-account-model/mysql
MYSQL_CMD="mysql -h127.0.0.1 -uroot" bash verify.sh
```

实测输出（本机 MySQL 26.7.0）：

```text
OK: 在用手机号重复被拒
OK: 已回收手机号可复用，历史行保留
OK: 部分唯一索引在 MySQL 上不支持（故用 live_key 派生列）
OK: 外键拒绝孤儿标识
OK: CHECK 拒绝非法 kind
全部通过
```

MySQL 不支持 `CREATE UNIQUE INDEX ... WHERE`（报 1064），所以用 `live_key`：`released_at` 为空时投影成 `type:value`，非空时投影成 `NULL`；唯一索引允许多个 `NULL`，已回收的行就不占号码了。

两个版本都复跑过，同一份脚本、同样五行 `OK:`：本机 Homebrew MySQL 26.7.0，以及 Docker `mysql:8.0`（8.0.46，3308 端口）。`CHECK` 从 8.0.16 起才真正生效，更早的 8.0 小版本会静默忽略。

## Ory Kratos 最小部署（v1.3.1 实测）

作为 Keycloak 的轻量替代，这次只验证到“能起、能建身份”：

```bash
cd tools/examples/49.1-account-model
docker run -d --name kratos -p 4433:4433 -p 4434:4434 \
  -v "$PWD/kratos:/etc/config" oryd/kratos:v1.3.1 \
  serve --dev --config /etc/config/kratos.yml
curl -X POST http://127.0.0.1:4434/admin/identities \
  -H 'Content-Type: application/json' \
  -d '{"schema_id":"default","traits":{"email":"alice@example.com"}}'
# 201，state=active；非法 email 返回 400；GET /admin/identities 能列出
```

`kratos/kratos.yml` 用 `dsn: memory`（进程重启即丢数据，只适合验证）与 dev 模式；`kratos/identity.schema.json` 是只含 `email` 的最小 schema。

浏览器登录流程没有跑：需要 self-service UI 与回调，不属于本示例的验证范围。

## Keycloak 闭环（25.0.6 + Java 21 实测）

`keycloak/verify-keycloak.sh` 在真实 Keycloak 上跑“离职当天禁用”：建 realm / client / 用户 → 用户登录成功 → Admin REST 禁用 → 立刻重试登录。

```bash
# 先启动 Keycloak（开发模式，不能上生产）
# 方式一：官方 distribution
curl -LO https://repo1.maven.org/maven2/org/keycloak/keycloak-quarkus-dist/25.0.6/keycloak-quarkus-dist-25.0.6.zip
unzip -q keycloak-quarkus-dist-25.0.6.zip && cd keycloak-25.0.6
KEYCLOAK_ADMIN=admin KEYCLOAK_ADMIN_PASSWORD=admin \
  ./bin/kc.sh start-dev --http-port 8080

# 方式二：Docker（2026-12-09 复跑通过）
# docker run -p 8080:8080 -e KEYCLOAK_ADMIN=admin \
#   -e KEYCLOAK_ADMIN_PASSWORD=admin quay.io/keycloak/keycloak:25.0.6 start-dev

# 再跑闭环
cd tools/examples/49.1-account-model/keycloak
KC_URL=http://127.0.0.1:8080 bash verify-keycloak.sh
```

实测输出：

```text
admin token: 899 chars
create realm: HTTP 201
create client: HTTP 201
create user alice: HTTP 201
--- 离职前登录 ---
access_token 长度: 1271 | expires_in: 300 | HTTP 200
disable user: HTTP 204
--- 离职后立刻登录 ---
{"error":"invalid_grant","error_description":"Account disabled"}
HTTP 400
```

25.0.6 的管理员变量是 `KEYCLOAK_ADMIN` / `KEYCLOAK_ADMIN_PASSWORD`（`KC_BOOTSTRAP_ADMIN_*` 在这个版本不生效，实测报 `user_not_found`）。

`expires_in: 300` 说明禁用只阻止新登录。已经签发的 access token 是自包含 JWT，资源端只做本地验签时，它在 `exp` 之前仍然有效。`verify-token-window.sh` 把这件事测了出来：

```text
access_token 1281 chars | refresh_token 645 chars | expires_in 300 | scope openid email profile
--- 禁用前 ---
本地验签：本地验签通过：sub=5e11e61e-...，剩余有效期 4m59s（没查用户状态与会话）
回查 userinfo：HTTP 200
disable user: HTTP 204
--- 禁用后 ---
本地验签：本地验签通过：sub=5e11e61e-...，剩余有效期 4m59s（没查用户状态与会话）
回查 userinfo：HTTP 401
--- 撤会话后 ---
本地验签：本地验签通过：sub=5e11e61e-...，剩余有效期 4m59s（没查用户状态与会话）
回查 userinfo：HTTP 401
```

输出里的“剩余有效期”每次跑都会变，不必逐字对齐。禁用后 `refresh` 立即报 `User disabled`；撤会话后旧 refresh token 报 `Session not active`。要压掉这个窗口，资源端必须回查（`userinfo` / introspection）或检查撤销列表，不能只验签名。

```bash
# 起好 Keycloak、跑过 verify-keycloak.sh 之后
cd tools/examples/49.1-account-model/keycloak
KC_URL=http://127.0.0.1:8080 bash verify-token-window.sh
# 需要 Go 1.21+；沙箱环境若不允许写默认 GOCACHE，先 export GOCACHE=$PWD/.cache/go-build
```

## 管理员变量与回滚演练（25.0.6 实测）

25.0.6 只认 `KEYCLOAK_ADMIN` / `KEYCLOAK_ADMIN_PASSWORD`。用 `KC_BOOTSTRAP_ADMIN_USERNAME` / `KC_BOOTSTRAP_ADMIN_PASSWORD` 起容器，健康检查仍是 200，但换令牌报 `401 invalid_grant`，日志里是 `error="user_not_found"`。

realm 导出演练：H2 在服务运行时被锁，直接 `kc.sh export` 报 `Database may be already in use`。正确顺序是先停服务、拷出 data 目录、离线导出，再启回：

```bash
docker stop kc49
docker cp kc49:/opt/keycloak/data /tmp/kc49-data
docker run --rm -v /tmp/kc49-data:/opt/keycloak/data -v /tmp/kc49-export:/tmp/export \
  quay.io/keycloak/keycloak:25.0.6 export --realm acme --file /tmp/export/acme-realm.json
docker start kc49
```

产物约 69.8 KB（69,879 字节，随更新时间浮动），含 1 个用户、7 个 client、3 个 realm 角色。

导入演练（2026-12-10）：起一个空数据目录的新容器，把 JSON 放进 `data/import`，用 `start-dev --import-realm` 启动，结果 realm、用户、client、密码凭证都在，alice 登录直接 200：

```text
realms: ['acme', 'master']
alice: 1 fb3a5c6f-e47b-4b53-8554-c016654728ab
clients: ['account', 'account-console', 'admin-cli', 'broker', 'cli', 'realm-management', 'security-admin-console']
--- 导入后 alice 登录 ---
HTTP 200
access_token 长度: 1271 | expires_in: 300 | error: None
```

注意：导出再导入，同一个用户的 `id`（也就是 OIDC 的 `sub`）保持不变；会变的是“重建空 realm 再手工建同名用户”或换 IdP。
