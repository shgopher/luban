# 48.5 Watch 与通知机制 · 示例包

对应正文：[48.5 Watch 与通知机制](../../../v2/L4-组件与技术/48-配置与协调/48.5-Watch与通知机制.md)

两个子目录，都要真跑：

| 目录 | 是什么 | 依赖 | 一句话 |
|---|---|---|---|
| `principle/` | 原理版：70 行的最小 watch broker | 只要 Go | 把「续传 / 压缩 / 队列满」四种结局跑出来 |
| `etcd/` | 生产版：真实 etcd 3.5.17 上的 watch 客户端 | Docker + `quay.io/coreos/etcd:v3.5.17` | 把 `ErrCompacted → LIST → rewatch` 跑出来 |

## 1. 原理版

```bash
cd principle
go run .
```

不需要任何外部组件。往 `put` 里加一行日志就能改成自己的例子；四个场景的期望值在正文的手算表里，与输出逐行对应。

原始输出：`principle/raw/raw.txt`。

**会漂的数**：没有。版本号从 1 开始自增，缓冲区写死 4，输出逐字节可复现。

## 2. etcd 生产版

### 起 etcd

```bash
docker run -d --name etcd485 -p 3379:2379 quay.io/coreos/etcd:v3.5.17 etcd \
  --name n1 --data-dir /etcd-data \
  --listen-client-urls http://0.0.0.0:2379 \
  --advertise-client-urls http://127.0.0.1:3379
```

端口用 3379 是为了不和 [48.4](../48.4-leader-election/etcd) 的 2379/2479/2579 撞车。

### 跑

```bash
cd etcd
go run . -scenario=basic      # LIST → WATCH → 4 条事件；注意缓存只有 3 个 key
go run . -scenario=resume     # 客户端下线，期间写 3 条，从 last_rev+1 补齐
go run . -scenario=compacted  # 压缩过界 → ErrCompacted → LIST → rewatch
go run . -scenario=restart    # 程序内部执行 docker restart etcd485（需要 docker 权限）
```

`-endpoints` 可以指向别的地址。每个场景开头都会 `Delete /watch-demo` 清一遍前缀，所以可以反复跑；`last_rev` 存在临时目录里，进程退出即删（生产上要落盘到自己的数据目录）。

### 原始输出

| 文件 | 场景 |
|---|---|
| `raw/raw-basic.txt` | 正常推送与客户端侧合并 |
| `raw/raw-resume.txt` | 客户端下线后从磁盘续传 |
| `raw/raw-compacted.txt` | 压缩过界，续传失败 |
| `raw/raw-restart.txt` | etcd 重启，库内静默重连 |

**会漂的数**：`revision` 每次运行都不同（全局递增，每次 `Delete` 也会 +1），`[  xxxms]` 的毫秒值随机器浮动。正文引用的是「相对关系」（送达几条、LIST 几次、缓存几个 key、rev 是否单调），不是具体 revision。

### 两个必须知道的实测结论

1. **`clientv3` 自己会重连。** `restart` 场景里应用层看不到任何断线日志，流由库内部按 `last_rev+1` 重挂。所以正文里那段「指数退避」真正适用的场合是服务端**明确取消**流（`ErrCompacted`、权限、未来的 revision），不是普通断网。
2. **`compact` 之后再 `compact` 同一个 revision 会报错。** 用 `etcdctl` 复现时，若提示 `required revision has been compacted`，说明这个点已经压过了，换一个更大的 revision 即可。

## 清理

```bash
docker rm -f etcd485
```
