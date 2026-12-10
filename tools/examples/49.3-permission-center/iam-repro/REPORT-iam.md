# 49.3 iam 真机复现报告（REPORT-iam）

> 复现日期：2026-12-10
> 源码：`marmotedu/iam` 提交 `47b3fa9d337a35a7b32f3519fc94024bb863a5d8`（2025-06-29）
> 结论：**完整单机全链路已跑通**（MySQL + Redis + iam-apiserver + iam-authz-server + iam-pump + MongoDB），
> 不是“组件级替代方案”。六条 P0 结论全部被真实运行证实；唯一卡点是 iam-pump 的 `mgo`
> 驱动连不上 MongoDB 8.x，换 MongoDB 4.4.29 后链路完整。

---

## 0. 一句话结论

| P0 结论 | 运行结论 | 关键证据 |
|---|---|---|
| 发布体无签名 | **证实**（字段存在但 `signature` 为空、`algorithm=0`） | 订阅端收到 `{"command":"PolicyChanged","payload":"","signature":"","algorithm":0}` |
| 消费端不验签 | **证实** | `handleRedisEvent` 只按 `Command` 入队；日志显示收到即 `Reloading` |
| 伪造通知被接受 | **证实** | 手动 `PUBLISH '{"command":"PolicyChanged"}'` 后，原本 deny 的判定变为 allow |
| 无周期性对账 | **证实**（源码只有 1s 合并队列；实测 12s 内不拉取） | 直写 MySQL 后等 12s 仍 deny，收到伪造通知才 allow |
| 审计先删后写 | **证实** | Mongo 故障时 pump 先删 Redis 2 条，再报 `no reachable servers`；重启后 Mongo 条数不变，2 条永久丢失 |
| 缓存读锁互斥 | **证实** | `GetSecret` 被另一个 `RLock` 阻塞 301.116417ms，说明用了 `Lock()` 而非 `RLock()` |

---

## 1. 环境

```text
OS          : macOS 15.6 (Darwin 24.6.0, arm64, Apple M1)
Go          : go1.27.1 darwin/arm64
MySQL       : mysqld 26.7.0 (Homebrew), mysql client 26.7.0
Redis       : redis-server v=8.10.2
MongoDB     : homebrew mongod 8.2.9；实际给 pump 用的是 4.4.29 x86_64 + Rosetta
iam commit  : 47b3fa9d337a35a7b32f3519fc94024bb863a5d8
```

端口分配（避免与其它并行任务冲突）：

| 组件 | 端口 |
|---|---|
| MySQL | 3308 |
| Redis | 6391 |
| MongoDB | 27018 |
| iam-apiserver HTTP / gRPC / HTTPS | 18080 / 18081 / 18443 |
| iam-authz-server HTTP / HTTPS | 19090 / 19443 |
| iam-pump healthz | 17070 |

数据目录全部在仓库内，未写 `/opt/homebrew`：

```text
.cache/iam-src        iam 源码副本（从只读仓库 cp -R，去掉 .git）
.cache/iam-bin        四个二进制
.cache/iam-run        日志、pid、运行时配置
.cache/iam-mysql      MySQL datadir
.cache/iam-mongo44    MongoDB 4.4 datadir
```

---

## 2. 构建（第 1 层）

### 2.1 第一次构建失败（原文保留）

```bash
$ cd .cache/iam-src
$ export GOFLAGS=-mod=mod GOMODCACHE=.../gomod GOCACHE=.../gocache
$ go build ./cmd/iam-apiserver
go: -mod may only be set to readonly or vendor when in workspace mode, but it is set to "mod"
        Remove the -mod flag to use the default readonly value,
        or set GOWORK=off to disable workspace mode.
EXIT=1
```

原因：iam 仓库自带 `go.work`，Go 1.27 在 workspace 模式下不允许 `-mod=mod`。
加 `GOWORK=off` 后成功。

### 2.2 成功构建

```bash
$ export GOFLAGS=-mod=mod GOWORK=off \
    GOMODCACHE=$PWD/.cache/gomod GOCACHE=$PWD/.cache/gocache
$ go build ./cmd/iam-apiserver ./cmd/iam-authz-server ./cmd/iam-pump ./cmd/iamctl
EXIT=0
$ go build -o .cache/iam-bin/iam-apiserver   ./cmd/iam-apiserver
$ go build -o .cache/iam-bin/iam-authz-server ./cmd/iam-authz-server
$ go build -o .cache/iam-bin/iam-pump        ./cmd/iam-pump
$ go build -o .cache/iam-bin/iamctl          ./cmd/iamctl
build iam-apiserver    EXIT=0
build iam-authz-server EXIT=0
build iam-pump         EXIT=0
build iamctl           EXIT=0
-rwxr-xr-x  31M  iam-apiserver
-rwxr-xr-x  30M  iam-authz-server
-rwxr-xr-x  38M  iam-pump
-rwxr-xr-x  26M  iamctl
```

### 2.3 二进制 `--version`

iam 的版本打印需要同时给 `--config`（cobra 的 `OnInitialize` 先读配置），否则会先报
`failed to read configuration file`：

```text
$ iam-apiserver --config=.../iam-apiserver.yaml --version
  gitVersion: v0.0.0-master+$Format:%h$
   gitCommit: $Format:%H$
gitTreeState:
   buildDate: 1970-01-01T00:00:00Z
   goVersion: go1.27.1
    compiler: gc
    platform: darwin/arm64
```

说明：这里是普通 `go build`，没走 Makefile 的 `-ldflags` 注入，所以 `gitVersion` 是占位符；
源码提交以 `git log` 的 `47b3fa9` 为准，不是二进制里的占位字符串。三个服务的 `--version` 都正常输出。

---

## 3. MySQL / Redis（第 2 层）

### 3.1 初始化 MySQL

```bash
$ mysqld --initialize-insecure \
    --datadir=$PWD/.cache/iam-mysql --basedir=/opt/homebrew
...
[Warning] [MY-010453] [Server] root@localhost is created with an empty password !
...
[System] [MY-015018] [Server] MySQL Server Initialization - end.
INIT_EXIT=0
```

启动：

```bash
$ mysqld --datadir=.../.cache/iam-mysql --basedir=/opt/homebrew \
    --port=3308 --socket=.../.cache/iam-run/mysql.sock \
    --pid-file=.../mysql.pid --log-error=.../mysqld.log \
    --bind-address=127.0.0.1 --mysqlx=OFF &
$ mysqladmin -h127.0.0.1 -P3308 -uroot ping
mysqld is alive
...
[System] [MY-010931] [Server] ... ready for connections. Version: '26.7.0'
  socket: '.../.cache/iam-run/mysql.sock'  port: 3308  Homebrew.
```

建库用户并导入 iam 自带 schema：

```bash
$ mysql --socket=.../mysql.sock -uroot -e "
    CREATE USER IF NOT EXISTS 'iam'@'127.0.0.1' IDENTIFIED BY 'iam123456';
    GRANT ALL PRIVILEGES ON *.* TO 'iam'@'127.0.0.1' WITH GRANT OPTION;"
$ mysql --socket=.../mysql.sock -uroot < .cache/iam-src/configs/iam.sql
LOAD_EXIT=0
```

`configs/iam.sql` 在 MySQL 26.7.0 上可直接导入，含 `policy` / `policy_audit` / `secret` / `user`
四张表和两个 `BEFORE DELETE` 触发器：

```text
Tables_in_iam
policy
policy_audit
secret
user
id  name   isAdmin
1   admin  1
Trigger              Event   Table   Timing
policy_BEFORE_DELETE DELETE  policy  BEFORE
user_BEFORE_DELETE   DELETE  user    BEFORE
```

### 3.2 登录与 CRUD

`configs/iam.sql` 里的 admin 密码是 `Admin@2021`（`Admin@2020` 实测失败）：

```bash
$ curl -s -XPOST -H'Content-Type: application/json' \
    -d'{"username":"admin","password":"Admin@2021"}' \
    http://127.0.0.1:18080/login
{"expire":"2026-12-11T11:23:36+08:00","token":"eyJhbGciOiJIUzI1NiIs..."}
# token 长度 248

$ curl -s -XPOST -H'Content-Type: application/json' \
    -d'{"username":"admin","password":"Admin@2020"}' http://127.0.0.1:18080/login
{"message":"incorrect Username or Password"}
```

创建普通用户 alice（`POST /v1/users` 在路由上是**免认证**的，这是正文“任何已登录用户都能给自己建 policy”之外的另一条边界）：

```json
{"metadata":{"id":38,"name":"alice",...},"status":1,"nickname":"alice",...}
```

创建 secret（返回的 `secretID` / `secretKey` 用于给 authz-server 签 JWT）：

```json
{"metadata":{"id":22,"name":"authztest",...},
 "username":"admin",
 "secretID":"fSudxatyacVz7dDtdN5w794EI3CFA3Ne50q2",
 "secretKey":"Qqtalz1Odf6tMbqqx29qkviqpHhy48ca",
 "expires":0,"description":"admin secret"}
```

创建 policy（ladon `DefaultPolicy`，`username` 由 JWT 中间件自动填成 admin）：

```json
{"metadata":{"id":47,"name":"authztest",...},
 "username":"admin",
 "policy":{"id":"authztest","description":"One policy to rule them all.",
   "subjects":["users:alice"],"effect":"allow",
   "resources":["resources:articles:<.*>","resources:printer"],
   "actions":["delete","<create|update>"],"conditions":{}}}
```

### 3.3 启动 apiserver / authz-server

apiserver：

```text
INFO server/genericapiserver.go:147 Start to listening the incoming requests on http address: 127.0.0.1:18080
INFO server/genericapiserver.go:166 Start to listening ... https address: 127.0.0.1:18443
$ curl -s http://127.0.0.1:18080/healthz
{"status":"ok"}
$ curl -sk https://127.0.0.1:18443/healthz
{"status":"ok"}
```

authz-server（gRPC 走 TLS，根证书是现场生成的 CA）：

```text
INFO apiserver/apiserver.go:55  Connected to grpc server, address: 127.0.0.1:18081
INFO apiserver/secret.go:30     Loading secrets
INFO apiserver/secret.go:53     Secrets found (1 total)
INFO apiserver/policy.go:32     Loading policies
INFO apiserver/policy.go:55     Policies found (1 total)[username:name]
INFO server/genericapiserver.go:147 Start ... http address: 127.0.0.1:19090
INFO server/genericapiserver.go:166 Start ... https address: 127.0.0.1:19443
```

证书说明：仓库自带的 `configs/cert/iam.pem` 的 issuer 是 `kubernetes-ca`，仓库里没有对应 CA，
且 `openssl verify` 失败；apiserver 的 gRPC 强制 TLS，authz-server 又用
`credentials.NewClientTLSFromFile(clientCA, "")` 校验服务端，所以必须现场生成一对
CA + server 证书（SAN 含 `IP:127.0.0.1`），否则 authz-server 起不来。

### 3.4 判定链路

```bash
$ iamctl jwt sign <secretID> <secretKey>
eyJhbGciOiJIUzI1NiIsImtpZCI6...
$ curl -XPOST -H"Authorization: Bearer $AUTHZ_TOKEN" \
    -d'{"subject":"users:alice","action":"delete",
        "resource":"resources:articles:ladon-introduction",
        "context":{"remoteIPAddress":"192.168.0.5"}}' \
    http://127.0.0.1:19090/v1/authz
{"allowed":true}

$ ... resource=resources:secret
{"allowed":false,"denied":true,"reason":"Request was denied by default"}
```

判定结果会写入 Redis：

```text
$ redis-cli -p 6391 llen analytics-iam-system-analytics
2
```

---

## 4. 通知链路（第 3 层）

### 4.1 真实发布体

先订阅，再通过 apiserver 写 policy：

```bash
$ redis-cli -p 6391 SUBSCRIBE iam.cluster.notifications
```

写成功后订阅端收到：

```text
subscribe
iam.cluster.notifications
1
message
iam.cluster.notifications
{"command":"PolicyChanged","payload":"","signature":"","algorithm":0}
```

**重要修正**：正文现在写“只 `json.Marshal(Notification{Command})`”，容易让读者以为报文只有
`{"command":"PolicyChanged"}` 一个字段。实际 `Notification` 结构体没有 `omitempty`，真实报文是
**四个字段**：

```json
{"command":"PolicyChanged","payload":"","signature":"","algorithm":0}
```

`signature` 为空字符串，`algorithm` 为 `0`（`crypto.Hash` 零值），即**没有有效签名**。
P0 结论“发布体无签名”成立，但正文措辞应改成“只填 Command，签名字段为空”，而不是“只有 command”。

### 4.2 带签名的 `RedisNotifier` 没有调用方

```text
$ grep -rn "RedisNotifier" --include=*.go .
./internal/authzserver/load/redis_signals.go:75:// RedisNotifier will use redis pub/sub channels to send notifications.
./internal/authzserver/load/redis_signals.go:76:type RedisNotifier struct {
./internal/authzserver/load/redis_signals.go:82:func (r *RedisNotifier) Notify(notif interface{}) bool {
```

只有定义，没有任何调用方。发布侧实际走的是：

```go
// internal/pkg/middleware/publish.go:54
message, _ := json.Marshal(load.Notification{Command: command})
// :56
if err := redisStore.Publish(load.RedisPubSubChannel, string(message)); err != nil {
```

消费侧 `handleRedisEvent`：

```go
// internal/authzserver/load/redis_signals.go:51-67
notif := Notification{}
if err := json.Unmarshal([]byte(message.Payload), &notif); err != nil { ... }
switch notif.Command {
case NoticePolicyChanged, NoticeSecretChanged:
    reloadQueue <- reloaded
...
```

只按 `Command` 入队，从未读 `Signature` / `SignatureAlgo`。

---

## 5. 伪造通知 + 无周期性对账（第 3 层）

### 5.1 无周期性对账

绕开 apiserver，直接往 MySQL 插一条策略（不发通知），等 12 秒：

```bash
$ mysql ... -e "INSERT INTO policy (id,name,username,policyShadow,extendShadow)
  VALUES (102,'recon2','admin','{\"id\":\"recon2\",...\"subjects\":[\"users:alice\"],
  \"effect\":\"allow\",\"resources\":[\"resources:recon2\"],\"actions\":[\"read2\"]...}','{}');"
INSERT_EXIT=0
$ sleep 12
$ curl -XPOST ... -d'{"subject":"users:alice","action":"read2",
    "resource":"resources:recon2","context":{}}' http://127.0.0.1:19090/v1/authz
{"allowed":false,"denied":true,"reason":"Request was denied by default"}
```

这 12 秒里 authz-server 日志没有任何 `Loading policies` / `reload` 记录。
源码侧 `internal/authzserver/load/load.go` 的 `reloadLoop` 只有 1 秒 ticker 去**合并队列**，
没有任何“定时拉全量”的循环——两者对上。

说明边界：12 秒只能证明“没有秒级/十秒级对账”；理论上不能排除“每小时对账”这种长周期。
但源码里没有这样的长周期循环，所以“无周期性全量对账”成立。

### 5.2 伪造通知被接受

手动发一条**只有 command、没有任何签名**的消息：

```bash
$ redis-cli -p 6391 PUBLISH iam.cluster.notifications '{"command":"PolicyChanged"}'
1
$ sleep 2
$ curl -XPOST ... -d'{"subject":"users:alice","action":"read2",
    "resource":"resources:recon2","context":{}}' http://127.0.0.1:19090/v1/authz
{"allowed":true}
```

authz-server 日志：

```text
INFO load/redis_signals.go:57 receive redis message {"command": "PolicyChanged",
  "payload": "{\"command\":\"PolicyChanged\"}"}
INFO load/redis_signals.go:61 Reloading secrets and policies
INFO load/load.go:131        Reload queued
INFO load/load.go:107        reload: cycle completed in 24.118167ms
```

结论：**任何能写 Redis 的进程都能伪造“策略变了”**，authz-server 不验签就重载；
`{"command":"PolicyChanged"}` 这种最小报文也照收。这条从“源码推断”升级为“运行证实”。

---

## 6. 审计链路（第 4 层）

### 6.1 先启动 pump（MongoDB 4.4.29）

先说卡点：Homebrew 的 MongoDB **8.2.9** 下 pump 一直：

```text
ERROR pumps/mongo.go:411 Mongo connection failed. Retrying. {"error": "no reachable servers"}
```

`mongosh` 对 8.2.9 的 `ping` 是通的，所以不是网络问题；是 iam-pump 用的
`github.com/vinllen/mgo`（2022 年版本，legacy `OP_QUERY`）与 MongoDB 8.x 握手不兼容。
改用 **MongoDB 4.4.29 x86_64 + Rosetta** 后 pump 正常连接、写入。

```text
$ /usr/bin/arch -x86_64 .cache/mongodb-macos-x86_64-4.4.29/bin/mongod \
    --dbpath=.cache/iam-mongo44 --port=27018 --bind_ip=127.0.0.1 ...
$ mongosh --quiet --port 27018 --eval 'db.runCommand({ping:1})'
{ ok: 1 }
$ iam-pump --config=...
INFO pump/pump/server.go:149 Init Pump: CSV Pump
INFO pump/pumps/mongo.go:245 Init {"url":"mongodb://127.0.0.1:27018/iam","collection_name":"iam_analytics"}
```

### 6.2 sink 正常

触发 2 次判定（一 allow 一 deny），Redis 队列从 0 变 2，pump 一轮后 Mongo 条数 7 → 9：

```text
before: mongo count = 7, redis LLEN = 0
after requests: redis LLEN = 2
pump log:
  2026-12-10 11:28:40 DEBUG pumps/mongo.go:428 Writing 2 records to collection: iam_analytics
  2026-12-10 11:28:40 INFO  pumps/mongo.go:442 Purging 2 records
  2026-12-10 11:28:43 DEBUG redis/redis.go:302 Unpacked vals: 0
after pump tick: redis LLEN = 0, mongo count = 9
```

Mongo 里的审计文档示例：

```json
{
  "username": "admin",
  "effect": "allow",
  "conclusion": "policies authztest allow access",
  "request": "{\"resource\":\"resources:articles:ladon-introduction\",\"action\":\"delete\",\"subject\":\"users:alice\",\"context\":{\"remoteIPAddress\":\"192.168.0.5\",\"username\":\"admin\"}}",
  "deciders": "[{\"id\":\"authztest\",...}]"
}
```

### 6.3 sink 故障：先删后写，2 条永久丢失

停掉 mongod，再触发 2 次判定：

```text
before: mongo count = 9
mongod stopped; redis LLEN = 2 after 2 decisions
pump log:
  2026-12-10 11:28:58 DEBUG pumps/mongo.go:428 Writing 2 records to collection: iam_analytics
  2026-12-10 11:28:58 INFO  pumps/mongo.go:442 Purging 2 records
  2026-12-10 11:29:04 ERROR pumps/mongo.go:446 Problem inserting to mongo collection: no reachable servers
after pump tick: redis LLEN = 0
restart mongod, count again: 9  （与故障前相同 => 2 条永久丢失）
```

对应源码：

```go
// internal/pump/server.go:104
analyticsValues := s.analyticsStore.GetAndDeleteSet(storage.AnalyticsKeyName)
...
// :128
writeToPumps(keys, s.secInterval)
```

`GetAndDeleteSet` 是 `TxPipelined(LRange + DEL)`，即**先从 Redis 删除**；`writeToPumps` 之后
才写 Mongo。写失败只 `log.Warnf`，没有重队列、没有重试、没有回滚。实测删除发生在
11:28:58，写失败报错在 11:29:04，重启后 Mongo 仍 9 条：这 2 条审计永久消失。
这条也从“源码推断”升级为“运行证实”。

---

## 7. 缓存读锁互斥（组件级 `_test.go`）

源码事实：`internal/authzserver/load/cache/cache.go` 的 `GetSecret` / `GetPolicy` / `Reload`
用的都是 `c.lock.Lock()`，不是 `RLock()`。为了不只靠读代码，写了一个同包测试：
让一个 goroutine 持 `RLock` 300ms，再调 `GetSecret`，如果读路径用的是 `RLock` 应当立即返回；
实测被阻塞 301ms：

```text
$ go test ./internal/authzserver/load/cache -run TestGetSecretSerializesWithReaders -v
=== RUN   TestGetSecretSerializesWithReaders
    lock_probe_test.go:43: GetSecret blocked 301.116417ms behind another reader's RLock:
      read path uses Lock(), not RLock()
--- PASS: TestGetSecretSerializesWithReaders (0.30s)
PASS
ok  github.com/marmotedu/iam/internal/authzserver/load/cache
```

结论：**缓存读路径互斥**，所有判定请求的 secret/policy 读取被一把互斥锁串行化。
这是性能/尾延迟问题，不是正确性问题；判定本身仍在内存里完成。

---

## 8. P0 逐条核实（汇总）

| # | P0 结论 | 结论 | 运行证据 |
|---|---|---|---|
| 1 | 发布体无签名 | 证实（措辞需修正） | 订阅端 `{"command":"PolicyChanged","payload":"","signature":"","algorithm":0}`；`signature` 空、`algorithm=0` |
| 2 | 消费端不验签 | 证实 | `grep Signature` 只命中类型定义和 `Sign()`，`handleRedisEvent` 不读签名字段；收到即入队 |
| 3 | 伪造通知被接受 | 证实 | 手动 `PUBLISH '{"command":"PolicyChanged"}'` 后 deny→allow，日志 `Reloading secrets and policies` |
| 4 | 无周期性对账 | 证实 | 直写 MySQL 后 12s 仍 deny；只有收到伪造通知才 allow；源码只有 1s 合并队列 |
| 5 | 审计先删后写 | 证实 | pump 先 `Purging 2 records`（Redis 清 0），6s 后 Mongo 写失败；重启后条数不变，2 条丢失 |
| 6 | 缓存读锁互斥 | 证实 | `GetSecret` 被另一个 `RLock` 阻塞 301.116417ms |

---

## 9. 没跑起来 / 卡点 / 边界

1. **iam-pump + MongoDB 8.2.9 不通**：`vinllen/mgo` 的 legacy `OP_QUERY` 与 MongoDB 8.x 不兼容，
   报 `no reachable servers`。换 MongoDB 4.4.29（x86_64 + Rosetta）后正常。
   这不是 iam 编译问题，是“老驱动钉死存储版本”的现成例子；生产要么钉 MongoDB 4.4/5.0，
   要么把 pump 的驱动换成 `mongo-go-driver`。
2. **只测了 Mongo sink**：ES / Kafka / CSV 等其它 pump 没有逐一跑；结论“写 sink 失败丢审计”
   对 Mongo sink 是实测，对其它 sink 是同一 `writeToPumps` 路径的合理外推。
3. **单机单节点，不是集群**：没有多 authz-server 节点、没有 Redis 主从/集群、没有 gRPC 多实例；
   本报告证明的是“单节点行为”，不证明集群下的一致性（集群只会让“通知丢失/伪造”影响面更大）。
4. **iam-watcher 没启动**：本次只关注通知与审计两条链路；watcher 的 `@every 1d` 清理任务与本次
   P0 无关。
5. **`iamctl` 会打一条配置告警**：`Config File "iamctl" Not Found in ...`，不影响 `jwt sign` 输出。
6. **`--version` 是占位符**：普通 `go build` 没注入 ldflags，版本字符串是
   `v0.0.0-master+$Format:%h$`；源码提交以 `git log` 为准。

---

## 10. 与正文对应关系 / 建议改写

正文目前是“源码静态核对”的口气。建议按下面改（只改 49.3 正文，不改其它文件）：

### 10.1 开头那句

现在：

> [marmotedu/iam](https://github.com/marmotedu/iam) 是一个 Go 写的企业级 IAM 项目（我们核对的是 2026-06-29 的提交 `47b3fa9`）。

建议改成：

> [marmotedu/iam](https://github.com/marmotedu/iam) 是一个 Go 写的企业级 IAM 项目。我们在本机把提交
> `47b3fa9` 真跑了一遍（macOS 15.6 arm64 / Go 1.27.1 / MySQL 26.7.0 / Redis 8.10.2，
> iam-apiserver 与 iam-authz-server 都是真实进程），下面的“实测”都来自这次运行；不是只读源码。

### 10.2 通知发布那段

现在：

> `internal/pkg/middleware/publish.go:54` 只 `json.Marshal(Notification{Command})`，没有调用签名函数；
> 消费端 `internal/authzserver/load/redis_signals.go:45-73` 只按 `Command` 入队，从不校验 `Signature`；
> 带签名的 `RedisNotifier` 没有任何调用方。

建议改成：

> `internal/pkg/middleware/publish.go:54` 只填 `Command` 就 marshal，`payload`、`signature` 留空，
> `algorithm` 是零值；我们在订阅端抓到的真实报文是
> `{"command":"PolicyChanged","payload":"","signature":"","algorithm":0}`，没有任何有效签名。
> 消费端 `internal/authzserver/load/redis_signals.go:45-73` 只按 `Command` 入队，从不校验 `Signature`；
> 带签名的 `RedisNotifier` 只有定义、没有调用方（`grep -rn RedisNotifier` 只命中 3 行）。
> 实测手动 `PUBLISH iam.cluster.notifications '{"command":"PolicyChanged"}'` 后，authz-server
> 立刻打印 `Reloading secrets and policies`，原来 deny 的判定变成 `{"allowed":true}`。

### 10.3 “通知丢了也没有机制自愈”那段

现在：

> 反过来，通知真的丢了也没有任何机制自愈。

建议改成：

> 反过来，通知真的丢了也没有任何机制自愈：我们绕开 apiserver 直接往 MySQL 插一条 allow 策略，
> 等 12 秒仍然 deny；只有再收到一条（伪造的）通知才变成 allow。`load.go` 里的 1 秒 ticker 只合并
> 队列中的重载请求，没有任何周期性全量对账。

### 10.4 审计“先删后写”那段

现在：

> 审计管线还有一处同类问题——`internal/pump/server.go:104` 先 `GetAndDeleteSet` 从 Redis 删除，
> `:128` 再写 sink，写失败只记日志不重试，**MongoDB / ES 抖动一次，这一批审计就永久丢失**。

建议改成：

> 审计管线还有一处同类问题——`internal/pump/server.go:104` 先 `GetAndDeleteSet` 从 Redis 删除，
> `:128` 再写 sink，写失败只记日志不重试。本机实测：把 mongod 停掉后再触发 2 次判定，
> pump 先打印 `Purging 2 records` 把 Redis 清空，6 秒后报
> `Problem inserting to mongo collection: no reachable servers`；重启 mongod，集合条数仍是 9，
> 这 2 条审计永久丢失。**MongoDB / ES 抖动一次，这一批审计就永久丢失**不是推测。

### 10.5 可加一句“老驱动钉版本”的边界

建议在表后或“不能照抄的边界”里补：

> 另外，`iam-pump` 用的 `github.com/vinllen/mgo` 仍是 legacy `OP_QUERY`：本机 MongoDB 8.2.9 下
> 它一直报 `no reachable servers`，换 4.4.29 才正常。用这套代码时，存储版本不是随便升的。

### 10.6 不要改的部分

“删除策略前先归档（`BEFORE DELETE` 触发器）”“策略全量预热进进程内存”“1 秒 ticker 只合并队列”
这三条与实测一致，可以保留；只需把“源码里是这么写的”语气换成“本机跑出来是这样”。

---

## 11. 怎么再起 / 怎么停

```bash
cd tools/examples/49.3-permission-center/iam-repro

./run.sh              # 全套：构建、起 MySQL/Redis/apiserver/authz/pump/Mongo、跑断言、结束停进程
KEEP=1 ./run.sh       # 保留现场，便于手工 curl / redis-cli / mongosh
./run.sh stop         # 只停 pid 文件记录的进程
```

`run.sh` 结束会自动停掉本脚本起的 mysqld / redis / mongod / iam 进程（`KEEP=1` 除外）。
数据目录不删除，下次启动直接复用；想从零开始可手动删 `.cache/iam-mysql` 与 `.cache/iam-mongo44`。
脚本首次运行会下载 MongoDB 4.4.29 x86_64（约 60MB）到 `.cache`，需要 Rosetta。

手工起停的关键命令（REPORT 里所有输出都可用这些复现）：

```bash
# MySQL
mysqld --datadir=.cache/iam-mysql --basedir=/opt/homebrew --port=3308 \
  --socket=.cache/iam-run/mysql.sock --pid-file=.cache/iam-run/mysql.pid \
  --log-error=.cache/iam-run/mysqld.log --bind-address=127.0.0.1 --mysqlx=OFF &
# Redis
redis-server --port 6391 --bind 127.0.0.1 --save '' --appendonly no --dir .cache/iam-redis &
# apiserver / authz / pump
.cache/iam-bin/iam-apiserver    --config=.cache/iam-run/config/iam-apiserver.yaml &
.cache/iam-bin/iam-authz-server --config=.cache/iam-run/config/iam-authz-server.yaml &
.cache/iam-bin/iam-pump         --config=.cache/iam-run/config/iam-pump.yaml &
# Mongo（pump 用）
/usr/bin/arch -x86_64 .cache/mongodb-macos-x86_64-4.4.29/bin/mongod \
  --dbpath=.cache/iam-mongo44 --port=27018 --bind_ip=127.0.0.1 &
```

---

## 12. 证据文件索引

| 文件 | 内容 |
|---|---|
| `evidence/00-environment.txt` | OS / Go / MySQL / Redis / Mongo 版本、iam 提交 |
| `evidence/01-build.txt` | `go build` 命令、EXIT=0、四个二进制大小 |
| `evidence/02-version.txt` | 三个服务的 `--version` 真实输出 |
| `evidence/03-mysql-schema.txt` | 四张表、admin/alice、两个触发器、policy 行 |
| `evidence/04-notification-publish.txt` | 订阅端收到的真实发布体 |
| `evidence/05-forged-notification.txt` | 直写库 12s deny → 伪造 PUBLISH → allow 的完整序列 + authz 日志 |
| `evidence/06-audit-pipeline.txt` | pump 成功 7→9、停 Mongo 后删除 2 条、写失败、重启仍 9、Mongo 文档 |
| `evidence/07-cache-read-lock.txt` | `GetSecret` 被 RLock 阻塞 301.116417ms 的 `go test` 输出 |
| `evidence/08-source-crosscheck.txt` | `RedisNotifier` 无调用方、`Signature` grep、pump 先删后写源码 |
| `evidence/09-startup-logs.txt` | apiserver/authz 启动、gRPC 连接、初始 secrets/policies 加载 |
| `probes/lock_probe_test.go` | 缓存读锁互斥测试源码 |

原始运行日志（未截断）在 `.cache/iam-run/`：`apiserver.log`、`authzserver.log`、`pump.log`、
`mysqld.log`、`runsh.log` / `runsh2.log`（`run.sh` 端到端输出，均 EXIT=0；最终版 11:32 跑的那次
报文捕获已修正为 `{"command":"PolicyChanged","payload":"","signature":"","algorithm":0}`）。
