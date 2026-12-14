# 18.2 同步 / 半同步 / 异步复制：可复跑证据

对应正文：[18.2 同步、半同步、异步](../../../v2/L1-分布式原理/18-数据复制/18.2-同步-半同步-异步.md)。

## 原理版（不依赖任何中间件）

```bash
cd tools/examples/18.2-replication-modes/principle
go run main.go        # 输出见 raw.txt
```

延迟全部写死：本地 fsync 2ms，A/B/C 三个副本分别在 3/5/40ms 收到并写入日志。
`raw.txt` 是本机 Go 1.27.1 / darwin 的原始回显；远程 Go 1.24.5 / linux 逐字一致。
数字可以直接手算：异步在 2ms 返回，半同步取 `max(2, min(3,5,40))=3ms`，全同步取 `max(2,3,5,40)=40ms`。

## 生产版（MySQL 8.0.46 半同步）

```bash
cd tools/examples/18.2-replication-modes/prod
bash run.sh           # 在装有 Docker 的 Linux 上跑；只新建容器/目录，不删除任何东西
```

- 镜像 `mysql:8.0.46`（已钉死）；容器 `luban182-src` / `luban182-rep1` / `luban182-rep2`，网络 `luban182-net`。
- 8.0.46 的插件叫 `rpl_semi_sync_source` / `rpl_semi_sync_replica`，库文件是 `semisync_source.so` / `semisync_replica.so`；老教程里的 `rpl_semi_sync_master` / `slave` 变量在本版本不存在。
- 测试口令只用于本实验，不要用在真实环境。
- `raw-prod.txt` 是远程（Linux，Docker 29.10.2）的真实回显；包含异步、半同步、收到≠回放、超时退化、等齐 2 个副本、AFTER_COMMIT / AFTER_SYNC 可见性、可退七组证据。

## 会漂的数字

- `raw-prod.txt` 中 `write_elapsed`（客户端计时）含 docker exec + mysql 客户端启动开销约 150ms；跨机器不可比。判断模式差异请看 `insert_ms`（服务端 `SYSDATE(6)` 计时）：异步 3.35ms、半同步 10.07ms、超时退化 1004.86ms。
- `Rpl_semi_sync_source_yes_tx` / `no_times` 是累计计数；重跑脚本时从当前值起算，只看前后差值。
- 原理版没有随机数，输出恒定；任何机器跑出来都应当和 `raw.txt` 逐字一致。
