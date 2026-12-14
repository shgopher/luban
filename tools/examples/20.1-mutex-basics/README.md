# 20.1 互斥问题与临界资源：示例区

对应正文：[20.1 互斥问题与临界资源：安全性、活性与容错](../../../v2/L1-分布式原理/20-分布式互斥/20.1-互斥问题与临界资源.md)。

- `principle/`：纯 Go 原理版，不依赖中间件；固定种子跑三笔账——时间戳并列击穿安全性、字典序全序修复、fencing token 拒绝旧持有者。
- `production/run.sh`：真实 Redis 7.4.1 生产版；`SET NX PX` 抢锁、`INCR` 发令牌、Lua 脚本原子校验，四场景 + 四条失败路径 + 可退。
- `raw/`：本机与远程原始回显。

## 跑法

```bash
cd principle && go vet ./... && go run .          # 三笔账
# 生产版镜像钉死 redis:7.4.1；本机：
docker run -d --name luban201-redis redis:7.4.1 redis-server --save '' --appendonly no
cd production && bash run.sh "docker exec luban201-redis redis-cli"
# 远程：bash run.sh "docker exec luban201-redis redis-cli"
```

## 真实输出

原理版（本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 逐字一致，见 `raw/local-principle.txt`、`raw/remote-principle.txt`）：

- 账 1：1000 轮里 597 轮时间戳并列（59.7%），规则 A（只比时间戳）安全性被破坏 597 轮。
- 账 2：规则 B（时间戳 + id 全序）1000 轮共进入 1000 人次，破坏 0 轮，每轮恰好 1 人。
- 账 3：存储层已见最大 token=1 时，旧持有者 token=1 被拒、新持有者 token=2 被接受、旧持有者恢复后 token=1 再被拒。

生产版（本机 Docker 与远程同为 redis:7.4.1，除 `os:` 行外逐字一致，见 `raw/local-production.txt`、`raw/remote-production.txt`）：

- 场景 1：`SET ... NX PX 30000` 返回 OK，`INCR` 得 token=1，Lua 校验 ACCEPT，资源写为 A。
- 场景 2：模拟租约到期后 B 抢锁得 token=2，Lua 校验 ACCEPT，资源写为 B。
- 场景 3：A 恢复后不带 fencing 裸写 → 资源变成 `A-STALE-WRITE`（双写发生）；加 fencing 后同一笔写返回 REJECT，资源仍是 B。
- 失败路径：`SET NX` 抢已存在的锁返回空（nil）；裸 `SET` 永远 OK（没有 fencing 就分不出新旧）；key 过期后 `GET` 返回空；过期后 `SET NX` 重新成功。
- 可退：只删本轮 `luban201:` 前缀的自有键，最后 `PING` 返回 PONG 确认实例仍在；不触碰任何既有数据。

## 浮动说明

- 生产版 `os:` 行随运行宿主机变化（本机容器为 aarch64，远程为 x86_64），判据是命令回显与布尔结论，不是这一行。
- `DEL` 返回的整数是「删掉的键个数」，随场景重放变化；判据看紧随其后的 `GET` / `SET NX` 结果。
- 原理版用固定随机种子，无时间戳、无环境变量，两端逐字一致；改输入就要重跑并同步正文数字。
- 租约到期在脚本里用 `DEL` 模拟（真实系统靠 `PX 30000` 自动过期），这样回显稳定可复跑；正文已写明这层替换。
