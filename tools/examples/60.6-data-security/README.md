# 60.6-data-security：数据安全与权限（策略编译 + PostgreSQL 16 RLS）

对应节：[60.6 数据安全与权限](../../../v2/L4-组件与技术/60-数据平台与数仓/60.6-数据安全与权限.md)。

两件交付物都在：原理版回答「行过滤、列脱敏和拒绝规则为什么不能靠应用层拼 SQL，策略编译 + 参数绑定怎么动」；生产版回答「在真实的 PostgreSQL 16 里，RLS、列级授权、脱敏视图、失败路径和回滚怎么落」。

## 目录

```text
principle/                 Go 策略编译演示（SQLite 内存库，12 条验收用例）
production/00_init.sql     表、角色、RLS 策略、列级授权、4 个 security_barrier 脱敏视图
production/policies/       v1_good.sql（正常）/ v2_bad.sql（误发「未设租户就放行」）
production/run_remote.sh   一键起容器、初始化、验证、失败路径、回滚、日志、清理
raw/                       真实回显（原理版本地、生产版远程）
```

## 跑法

环境：原理版在本机 macOS + Docker 29.9.2 的 `golang:1.27.1-bookworm`（Go 1.27.1）实跑；生产版在远程 Ubuntu 24.04.1 LTS + Docker 29.10.2 的 `postgres:16-alpine`（PostgreSQL 16.16，镜像 ID `sha256:74da1b01…`，内存限制 256 MB，端口 16060→5432）实跑。远程服务器当时被其他任务占满（load 17–23），原理版在远程 Docker 里 CGO 编译 `go-sqlite3` 超时，因此按「远程优先、不行回退本地 Docker」改用本地 Docker 实跑，输出与正文一致。

```bash
# 原理版：gofmt、go vet、运行 12 条验收用例
cd principle
docker run --rm -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -w . && echo "gofmt:[$(gofmt -l .)]" && go vet ./... && echo VET_OK && go run .'

# 生产版：在示例目录下执行；脚本会自动清理自己创建的容器
cd ../production
bash run_remote.sh
```

## 真实输出

完整回显见 `raw/00-principle-local.txt` 与 `raw/10-production-remote.txt`。关键几行：

```text
# 原理版（golang:1.27.1-bookworm，本地 Docker）
gofmt:[]
VET_OK
=== A. 应用层拼接（错误示范）===
  t1 分析师传入 "amount_cents > 0 OR 1=1" -> 返回 4 行：[[o1 t1] [o2 t1] [o3 t2] [o4 t2]]

=== B. 策略编译：同样的过滤，值走参数绑定 ===
  返回 0 行（注入串被当成字符串值）
  通过 12/12
  SELECT ... FROM orders WHERE tenant_id = ? AND amount_cents > ? LIMIT ?
  params=[t1 15000 100]

# 生产版（postgres:16-alpine / PostgreSQL 16.16，远程 Ubuntu Docker）
== 0. 环境与版本 ==
pg_image_id=sha256:74da1b01945a2d0fa0970e7fdcb172e5b8efc45f87d0ead19be6f95f0c0e663d
postgres (PostgreSQL) 16.16
PostgreSQL 16.16 on x86_64-pc-linux-musl, compiled by gcc (Alpine 15.2.0) 15.2.0, 64-bit
== 1. 初始化 ==
00_init.sql OK
 admin_read_all   | {admin_owner,admin_view}                       | true
 tenant_isolation | {analyst,app_owner,finance,mask_owner,support} | (tenant_id = current_setting('app.tenant'::text, true))
== 2. analyst t1 基表（行过滤 + 列授权）== -> o1/o2 两行
== 3. analyst t1 脱敏视图 == -> 138****0001 / 138****0002
== 4. support t1 脱敏视图（只留后 4 位）== -> *******0001 / *******0002
== 5. finance t1 脱敏视图（phone 返回 NULL）== -> 两行 phone 为空
== 6. admin_view 全量视图 == -> 4 行，o4 为 139****0004
== 7. analyst t2（同一角色，租户来自会话）== -> o3/o4，139****0003/0004
== F1. 未设置 app.tenant：fail-closed 返回 0 行 == -> (0 rows)
== F2a. 去掉 FORCE 后，表 owner 绕过 RLS == -> 4 行
== F2b. 重新加回 FORCE，owner 又被策略挡住 == -> 2 行
== F3a. 给 analyst 补基表 phone 列权限：明文泄露 == -> 13800000001 / 13800000002
== F3b. 回收 phone 列权限：permission denied ==
ERROR:  permission denied for table orders
== F4. 同一连接把 app.tenant 改成 t2：RLS 跟着会话变量走 == -> o3/o4
== R1. 误发 v2 策略（未设置租户就放行）== -> 4 行
== R2. 回滚到 v1 策略 == -> 未设租户 0 行；设 t1 返回 o1/o2
== 清理 ==
残留容器数: 0
```

## 失败路径与回退

- F1：连接没设置 `app.tenant`，策略比较 `tenant_id = NULL`，返回 0 行（fail-closed）。补法：连接池从认证上下文设置租户，设置失败就报错。
- F2：忘写 `FORCE ROW LEVEL SECURITY`，表 owner 绕过 RLS 看到 4 行。补法：`ALTER TABLE orders FORCE ROW LEVEL SECURITY`。
- F3：给 `analyst` 补了基表 `phone` 列权限，直接查基表拿到明文。补法：`REVOKE SELECT (phone) ON orders FROM analyst`，只让应用走脱敏视图。
- F4：同一连接把 `app.tenant` 改成 `t2`，查询跟着返回 t2 两行。边界：租户变量只能由服务端认证后写入，不能来自请求参数。
- 回退：误发 `policies/v2_bad.sql` 后，重新执行 `policies/v1_good.sql`，未设租户回到 0 行、设 `t1` 回到 2 行。

## 浮动说明

- 原理版的 4 行订单（o1–o4）和生产版完全一致；两层的角色规则一致：analyst 前三后四、support 只留后四位、finance 的 phone 为 `NULL`、admin 跨租户看 4 行。
- 生产版的镜像 ID 会随 `postgres:16-alpine` 标签更新而变化；本次固定为 `sha256:74da1b01…`，正文已记录。版本行为以实际 `select version()` 为准。
- Ranger 与 Snowflake 的片段只是官方文档形态的示意，未在本次环境实跑；正文已标注「示意，未实测」，不计入本示例的真实输出。
- 验证结束后已删除远程 `/root/luban606-verify`、`/root/luban606-gocache`、`/root/luban606-gopath` 并确认无 `luban606` 容器（见远程清理回显 `raw/20-cleanup-remote.txt`）；未删除服务器既有镜像与其他任务容器。