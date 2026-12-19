# 65-overview：多租户 SaaS · 五笔账

对应节：[第 65 章 多租户 SaaS · 概论](../../../v2/L4-组件与技术/65-多租户SaaS/0-概论.md)。

这个小程序只用 Go 标准库，把 65.1–65.5 每一节「原理版」的同一组输入搬进一个程序，每节一行输出。它不连 PostgreSQL、Redis、KMS、Nginx，也不替代各节自己的原理版与生产版；它只负责让「概论里的五行数字」在任何一台有 Go 1.27.1 的机器上都能一模一样地跑出来。

## 跑法

前置：Go 1.27.1。不读文件、不联网、不取系统时间。`[2]` 用 `crypto/rand` 生成密钥，但输出只打印「密文长度 + 解密成功/失败 + 两条明文异或值」，异或值只由两条明文决定（`amount=100` 与 `amount=999`），所以打印结果与随机数无关，每次一致。

```bash
cd tools/examples/65-overview
gofmt -l .            # 无输出
go vet main.go
go run main.go
```

本次验证在远程 Ubuntu 服务器的 Docker 里完成（`--rm` 跑完即删、`--network none` 不联网），钉死镜像 `golang:1.27.1-bookworm`：

```bash
docker run --rm --network none -v /root/luban65/65-overview:/w -w /w \
  golang:1.27.1-bookworm \
  sh -c 'gofmt -w main.go; gofmt -l main.go; go vet main.go && echo VET_OK; go run main.go; echo GO_RUN_RC=$?'
```

远程环境：`Ubuntu 24.04.1 LTS`（1 核 / 1968 MB），`Docker version 29.10.2`，容器内 `go version go1.27.1 linux/amd64`。原始回显见 [raw/docker-run-2026-12-18.log](raw/docker-run-2026-12-18.log)：`gofmt -l main.go` 无输出、`VET_OK`、`GO_RUN_RC=0`。

## 真实输出

```text
第 65 章 多租户 SaaS · 五笔账（与 65.1–65.5 每节的原理版同一组输入）

[1]  租户隔离：t-001→pool-a、t-002→pool-a、t-003→dedicated-9、t-004→拒绝(fail closed: t-004 state=migrating)、t-005→拒绝(fail closed: t-005)（路由 3/5、fail-closed 2/5）；变更通知后 t-003→pool-b
[2]  数据合规：offset 第 3 页=[9 10 11 12]（9、10 重复）、keyset 第 3 页=[11 12]；crypto-shred 后 t-002 密文 52 字节仍在、解密=cipher: message authentication failed，t-001 ok；nonce 复用 C1 xor C2 = P1 xor P2 = 00000000000000080909（相等=true）
[3]  计费与配额：9 条事件 → t-001 2026-10=300、t-001 2026-11=420、t-002 2026-10=170、迟到补记=50（重复 2、迟到 1、乱序 3、计入 6）；重放一致=true；幂等键漏租户 t-002=70（少收 100 次，58.8%）；迟到并进已发账单=350（差 16.7%）；配额 100/1000 并发：先查再扣放行 1000（超卖 900）、CAS 放行 100（拒绝 900、超卖 0）、预扣 100 成功 80 忘了退→计费 100（多收 25%）退后→计费 80
[4]  定制与版本：四级继承 region=eu(租户(T1042))、retention_days=90(平台默认)、sso=true(套餐(pro))、sso_meta=https://idp.example.com(套餐(pro))、timeout_s=120(用户(u7))；坏配置 3/3 被拒；版本矩阵 540 名义/92 可达（17.0%，38.3h） [N=1 180/60(33.3%,25.0h)；N=2 360/84(23.3%,35.0h)；N=3 540/92(17.0%,38.3h)；N=4 720/96(13.3%,40.0h)]；配置 30→8 后 92→40（16.7h，省 21.7h≈2.7 人日）；回归 全测 6 个 2.5h + 抽样 28 个 11.7h = 14.2h
[5]  租户级灰度：nova 租户桶=03(v2=true) 用户桶 alice=80(v2=false) bob=39(v2=false) | acme 租户桶=31(v2=false) 用户桶 alice=08(v2=true) bob=95(v2=false) | pulse 租户桶=34(v2=false) 用户桶 alice=31(v2=false) bob=12(v2=true) | quartz 租户桶=58(v2=false) 用户桶 alice=97(v2=false) bob=94(v2=false)（按用户切切开的租户 2/4）；200×40 按用户 v2 9.9%（790/8000）、租户内分裂 198/200；按租户 v2 10.0%（800/8000）、分裂 0/200

五行都来自同一套输入：把它们连起来读，就是从「数据放哪」到「变更怎么放」的一条多租户底线。
```

## 每行对应哪一节

| 行 | 对应节 | 同源输入 | 单独复算 |
|---|---|---|---|
| `[1]` | [65.1 租户隔离模型](../../../v2/L4-组件与技术/65-多租户SaaS/65.1-租户隔离模型.md) | 5 个租户 + `t-003` 迁移 | `tools/examples/65.1-router/router/main.go` |
| `[2]` | [65.2 数据隔离与合规](../../../v2/L4-组件与技术/65-多租户SaaS/65.2-数据隔离与合规.md) | 12 行导出、24 字节邮箱、`amount=100/999` | `tools/examples/65.2-export/principle/export/main.go` |
| `[3]` | [65.3 计费与配额](../../../v2/L4-组件与技术/65-多租户SaaS/65.3-计费与配额.md) | 9 条事件、上限 100 / 1000 并发、100 预扣 | `tools/examples/65.3-meter/principle/{meter,quota}/main.go` |
| `[4]` | [65.4 定制化与版本管理](../../../v2/L4-组件与技术/65-多租户SaaS/65.4-定制化与版本管理.md) | 4 层配置、30/6/25min、配置 30→8 | `tools/examples/65.4-config/{config,matrix}/main.go` |
| `[5]` | [65.5 租户级灰度发布](../../../v2/L4-组件与技术/65-多租户SaaS/65.5-租户级灰度发布.md) | 4 租户 × 2 用户、200×40 放大 | `tools/examples/65.5-plan/principle/main.go`、`tools/examples/65.5-plan/split/main.go` |

改任一节的输入或公式，这里就应当对不上；对不上以该节原理版的原始回显为准，并回头改概论。