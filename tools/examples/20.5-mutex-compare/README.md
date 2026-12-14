# 20.5-mutex-compare：三种互斥算法的消息账与生产验证

对应正文：[20.5 三种算法对比](../../../v2/L1-分布式原理/20-分布式互斥/20.5-三种算法对比.md)。

- `main.go`：纯 Go 原理版，不依赖中间件；按算法的关键路径推进 10 秒闭环仿真，比较每次进入消息数与每秒消息量。
- `production/run.sh`：真实 etcd 3.5.16 生产版；两个客户端争锁、租约到期、fencing 拒旧写、两条失败路径与只读回退。
- `raw/`：本机与远程的原始回显。

## 跑法

```bash
cd tools/examples/20.5-mutex-compare
go vet ./... && go run .                 # 原理版
bash production/run.sh                   # 生产版：需 Docker 与 quay.io/coreos/etcd:v3.5.16
```

原理版无随机数，输出固定；生产版中的租约 ID、健康耗时与 `mod_revision` 随轮次变化，判据是布尔结论与报错文本。远程验证用公钥登录 `root@189.24.91.75`，只写 `/tmp/luban205-remote-20261213/` 下自有目录，容器名 `luban205-etcd`，未删改任何既有对象；用户口令未使用、未落盘。

## 真实输出

原理版（本机 Go 1.27.1/darwin/arm64 与远程 Go 1.24.5/linux/amd64 逐字一致，见 `raw/local-principle.txt`、`raw/remote-principle.txt`）：

- 表 A：`N=5/10/50` 时集中式 3 条、Lamport `3(N−1)` 条、RA `2(N−1)` 条、令牌环满载 1 跳/次。
- 表 B：`N=10、C=2ms、L=1ms` 时，集中式 750 条/秒，Lamport 9002 条/秒，RA 6001 条/秒；环在 `K=1/2/5/10` 时分别是 833/714/500/333 条/秒。
- 校验行：`2500×3=7500`、`3334×27=90018`、`3334×18=60012`；断言通过。

生产版（本机与远程结论一致，见 `raw/local-production.txt`、`raw/remote-production.txt`）：

- 场景 1：两个客户端用 `txn` 比较 `mod("/luban205/lock") = "0"`，A 为 `SUCCESS`、B 为 `FAILURE`，当前持有者 A，互斥成立。
- 场景 2：8 秒租约到期后查询显示 `already expired`，键消失，B 重新获取成功。
- 场景 3：旧 token 的 `txn` 为 `FAILURE`，新 token 为 `SUCCESS`，`STALE_FENCED=true`、`FRESH_ACCEPTED=true`，最终值 `FRESH`。
- 场景 4：错误端点 `rc=1, connection refused`；非法租约 ID `rc=128, bad lease ID`；旧 token 复核 `FAILURE`。
- 可退：只读 `endpoint health` 与 `get` 退出码 0，不写不删。

## 浮动说明与边界

- 原理版是离散事件账本，不模拟网络拥塞、GC 暂停和真实选举；它回答「协议规定的消息数随 N、K 怎么变」，不回答「线上 etcd 能扛多少 QPS」。
- 生产版本节聚焦推荐上生产的集中式：RA 的全票与令牌环的环维护没有对应的生产级默认组件，不拿容器数量假装实现它们。
- 脚本只给自有键绑短租约让 etcd 自动过期，不执行 `del`；同名容器复用，不停止或删除其他容器、网络、镜像与数据。
