# 16.5 最终一致性：可复跑示例

对应正文：[16.5 最终一致性](../../v2/L1-分布式原理/16-一致性模型/16.5-最终一致性.md)。

## 跑法

原理版（不需要 Docker，不联网、不取时间、不用随机数）：

```bash
cd principle
GO111MODULE=off go run main.go        # 输出见 raw.txt
GO111MODULE=off go vet main.go
```

生产版（Redis 7.4.1，两个实例；本机与远程都用容器内的 redis-cli，远程宿主没有 redis-cli）：

```bash
docker run -d --name luban165-redis-a -p 16393:6379 redis:7.4.1 redis-server --save "" --appendonly no
docker run -d --name luban165-redis-b -p 16394:6379 redis:7.4.1 redis-server --save "" --appendonly no
CA=luban165-redis-a CB=luban165-redis-b bash prod/run.sh
```

脚本只创建键并覆盖自己的 `l165:*` 键，不执行 `DEL`、不删容器、不删目录。重复运行结果逐字一致（`HSET` 的新增字段返回码已改成读取实际值）。

## 真实输出

- `raw.txt`：本机 Go 1.27.1 / darwin；`raw-remote.txt`：远程 Go 1.24.5 / linux，逐字一致。
- `prod/raw-prod.txt`：本机 Docker 29.9.2 + Redis 7.4.1；`prod/raw-prod-remote.txt`：远程 Docker 29.10.2 + Redis 7.4.1，逐字一致。

关键回合：

```
分区中  A 计数=3 值=A:第3次写(ts=203) | B 计数=2 值=B:第5次写(ts=105)
合并一次 A 计数=5 值=A:第3次写(ts=203) | B 计数=5 值=A:第3次写(ts=203)
写序号   A 计数=5 值=B:第5次写(ts=5) | B 计数=5 值=B:第5次写(ts=5)
```

```
A gc=3/0 sum=3 reg=A:第3次写 ts=203
B gc=0/2 sum=2 reg=B:第5次写 ts=105
A gc=3/2 sum=5
B gc=3/2 sum=5
A now=A:第3次写 ts=203
B now=A:第3次写 ts=203
```

## 浮动说明

- 原理版完全确定，任何机器任何 Go 版本都应该逐字一致。
- 生产版的 Lua 脚本哈希会随脚本文本改变；正文里的哈希只用于识别那次报错，不是要背的常数。
- 可退步骤用「写序号」作为权威值覆盖双方的 LWW 寄存器；真实系统应把写序号随业务响应返回，而不是靠人手填。

## 远程现场

远程只新建 `/tmp/luban165-verify/`、两个容器（`luban165-redis-a`、`luban165-redis-b`），未删除任何远程容器、镜像、文件、目录或数据。

## 三、读修复 / hinted handoff / Merkle 反熵补充演示

对应正文新增的三个 H3 小节。程序在 `repair/main.go`，纯 Go 标准库，无外部依赖：

```bash
cd repair
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go   # 输出见 ../raw-repair-local.txt
```

`raw-repair-local.txt` 要点：

- 读修复：A、B、C 三个副本的 `order:7` 分别是 v3/v1/v2，R=2 读到 A、B 后回写 v3，`repaired=2`。
- hinted handoff：B 宕机时 A 代存 `user:9@v4` 的 hint，重试失败保留，B 恢复后补发并删除 hint；迟到的 v4 重放被版本比较拒绝。
- Merkle 反熵：8 个叶子中 B 的 `k2`、`k5`、`k7` 有差异，递归比较 13 个节点后只定位并补传这 3 个 key，根哈希恢复一致。

输出完全确定，不依赖机器或随机数；改键数、版本号或差异位置会改变节点比较次数和哈希值，属预期。
