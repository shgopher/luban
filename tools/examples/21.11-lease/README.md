# 21.11 领导者租约：示例区

对应正文：[21.11 领导者租约](../../../v2/L1-分布式原理/21-共识与选主/21.11-领导者租约.md)。

- `principle/`：纯 Go 原理版，不依赖任何中间件；固定输入，算出成本表、漂移余量、双端等待空档、暂停恢复判定与 fencing 令牌比较。
- `production/run.sh`：真实 etcd 3.5.16 生产版；授租、保活、到期、历史修订读、fencing 原子比较、三条失败路径与只读回退。
- `raw/`：本机与远程的原始回显。

## 跑法

```bash
cd principle && go vet ./... && go run .      # 六段账
cd ../production && bash run.sh              # 需 Docker 与 quay.io/coreos/etcd:v3.5.16 镜像
```

镜像钉死为 `quay.io/coreos/etcd:v3.5.16`，脚本检测到缺镜像时打印拉取命令与可替换的钉死版本（3.5.15 / 3.5.17），不静默换源。远程验证用公钥登录 `root@189.24.91.75`，只写 `/tmp/luban211-remote-20261213/` 下自有目录，容器名为 `luban211-etcd`，未删改任何既有对象；用户口令未使用、未落盘。

## 真实输出

原理版（本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 逐字一致，见 `raw/local-principle.txt`、`raw/remote-principle.txt`）：

- 成本：QPS=10000、T=10s 时，多数派确认每秒 10000 次往返，租约读 0.10 次，相差 100000×。
- 漂移余量：T=10s、ρ=100ppm 为 1.00ms；扣掉 50ms 固定开销后可用 9949.0ms，相对损失 0.5%。
- 双端等待：授租方最早 10.000s 授新，持租方最晚 9.949s 停手，留 51.0ms 空档；晚停 2ms 就重叠 2ms。
- 暂停恢复：T=10s、GC 从 2s 暂停 12s，缓存 bool 判定 true（错），用单调时钟逐次检查判定 false（对）。
- fencing：旧令牌 rev=7 比较失败，新令牌 rev=9 比较成功。

生产版（本机与远程结论一致，见 `raw/local-production.txt`、`raw/remote-production.txt`）：

- 场景 1：`lease grant 5` 得到租约 ID，`put /luban211/owner A --lease=<id>` 绑定成功，读回 A。
- 场景 2：保活中 `LEASE_ALIVE=true`；停掉保活、TTL 走完后 `KEY_PRESENT=false`，租约查询显示 `already expired`。
- 场景 3：按旧修订读仍可读回 A（`HISTORY_STILL_READABLE=true`），当前读为空（`CURRENT_VALUE_GONE=true`）——历史值可查不等于当前授权有效。
- 场景 4：旧 mod_revision 的 txn 返回 `FAILURE`（`OLD_FENCED=true`），新 mod_revision 返回 `SUCCESS`（`NEW_ACCEPTED=true`），最终值 FRESH。
- 场景 5：错误端点 rc=1 `connection refused`；过期租约查询 rc=0 但输出 `already expired`（**判据要看输出，不只看退出码**）；非法租约 ID rc=128 `bad lease ID`。
- 可退：只读 `endpoint health` 与 `get`，退出码 0，不写不删。

## 浮动说明

- 租约 ID、mod_revision、健康耗时、JSON 里的日志时间戳随运行轮次变化；判据是上面列出的布尔结论与报错文本。
- 原理版无随机数与时间戳，两端逐字一致；改输入就要重跑并同步正文数字。
- 生产版到期删除的是脚本本轮新建的自有键，不触碰任何既有对象；重跑用同一键名覆盖即可，不需要清理。
