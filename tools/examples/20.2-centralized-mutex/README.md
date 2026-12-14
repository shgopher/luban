# 20.2 集中式互斥：示例区

对应正文：[20.2 集中式互斥：协调者、租约、fencing token](../../../v2/L1-分布式原理/20-分布式互斥/20.2-集中式互斥.md)。

- `principle/`：纯 Go 原理版，不依赖任何中间件。固定输入 t=0/3/21，算出 token=42/43、租约到期、旧令牌被拒、当前令牌放行四段账。
- `production/run.sh`：真实 etcd 3.5.16 生产版。一次 txn 原子授权、`mod_revision` 当 token、租约到期自动释放、fencing 比较、四条真实失败路径与只读回退。
- `raw/`：本机与远程原始回显。

## 跑法

```bash
cd principle && go vet ./... && go run .      # 原理版四段账
cd ../production && bash run.sh               # 需 Docker 与 quay.io/coreos/etcd:v3.5.16 镜像
```

镜像钉死为 `quay.io/coreos/etcd:v3.5.16`；缺镜像时脚本打印拉取命令与可替换的钉死版本（3.5.15 / 3.5.17），不静默换源。远程验证用已配置的公钥登录 `root@189.24.91.75`，只在 `/tmp/luban202-remote-20261213/` 下写自有目录、创建自有容器 `luban202-etcd` 与键 `/luban202/lock-<时间戳>`；不删除、不改动任何既有对象，用户口令未使用、未落盘。

## 真实输出

原理版（本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 逐字一致，见 `raw/local-principle.txt`、`raw/remote-principle.txt`，sha1 `0dd71a30…`）：

- t=0：A 拿锁，`token=42`，`ttl=15s`，到期 t=15。
- t=3：B 申请被拒，因为 A 的租约未到期，编号没有增加。
- t=21：A 的租约早已过期，B 拿到 `token=43`。
- 存储侧：旧 token=42 被拒（`42 < 43`），当前 token=43 连续两次写入都放行（`43 >= 43`）。

生产版（本机与远程结论一致，见 `raw/local-production.txt`、`raw/remote-production.txt`）：

- 场景 1：一次 txn 的 `create=0` 判断加 `put --lease=5` 成功，token 就是键的 `mod_revision`（本机 7、远程 2）。
- 场景 2：保活期间 `LEASE_ALIVE=true`；停掉保活并等租约过期后，租约查询输出 `already expired`，键消失，`KEY_PRESENT=false`。
- 场景 3：新持有者拿到更大的 revision，`TOKEN_ADVANCED=true`。
- 场景 4：旧 token 的 txn 返回 `FAILURE`，新 token 返回 `SUCCESS`，`OLD_FENCED=true NEW_ACCEPTED=true`，最终值 FRESH。
- 场景 5：错误端点 rc=1 `connection refused`；过期租约写入 rc=1 `etcdserver: requested lease not found`；非法 txn 语法 rc=3 `malformed comparison`；已有持有者时重复授权 rc=0 但返回 `FAILURE`（**判据要看输出，不只看退出码**）。
- 可退：只读 `endpoint health` 与 `get`，退出码 0，不写不删。

## 浮动说明

- 生产版的租约 ID、`mod_revision`、健康耗时、日志时间戳、键名后缀 `<时间戳>` 随运行轮次变化；判据是上面列出的布尔结论与报错文本。
- 每次运行新建自有键名，避免上一轮 fencing 留下的无租约值挡住 `create=0`；不复用、不清理旧键。
- 原理版无随机数与时间戳，两端逐字一致；改输入就要重跑并同步正文数字。
