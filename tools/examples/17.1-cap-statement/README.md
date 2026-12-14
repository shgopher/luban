# 17.1 CAP 的由来与准确表述 · 示例区

对应正文：[17.1 CAP 的由来与准确表述](../../../v2/L1-分布式原理/17-CAP与PACELC/17.1-CAP的由来与准确表述.md)。

## 跑法与前置

原理版只需 Go 1.24+，只用标准库，不联网、不取系统时间、不用随机数：

```bash
cd tools/examples/17.1-cap-statement
go vet ./...
go run . | tee raw/local.txt
```

远程 Linux 复核（本机 Go 1.27.1 / macOS arm64，远程 Go 1.24.5 / Ubuntu 24.04 x86_64）：

```bash
ssh root@<host> 'mkdir -p /tmp/luban171-verify-20261214/raw'
scp go.mod main.go root@<host>:/tmp/luban171-verify-20261214/
ssh root@<host> 'cd /tmp/luban171-verify-20261214 && go vet ./... && go run . > raw/remote.txt 2>&1'
```

两端回显逐字一致，sha1 `ab1512acdadb4a6e516aa534c33df08a44fdf43e`（`raw/local.txt`、`raw/remote.txt`）。

## 复现什么

原理版四行账：

```text
[1] 分区前：A=0 B=0，两边同步
[2] 分区后 W(x=1) 落到 A：A=1；消息丢失：B=0
[3] AP 读 B：回答 0（每个请求都有回答，但线性一致要求读到 1）
[3] CP 读 B：拒绝回答 UNAVAILABLE（没有返回旧值，但这个请求没得到结果）
[3] 控制组：先同步再读 -> B=1，C 与 A 同时成立
[4] 精确 P(至少一次)=1-(1-0.0010)^1000=63.23%
[4] 泊松近似 1-e^-(1000*0.0010)=63.21%（e 是自然常数，约 2.71828）
```

第 [4] 行的 0.1% 是假设值，只用来说明「链路一多，分区就从黑天鹅变成例行事件」；真实故障率取决于机房、运营商与云厂商，不是生产 SLA。

## 生产版：etcd 与 Redis 的真实回显

镜像钉死：`quay.io/coreos/etcd:v3.5.16`（sha256 前缀 `d967d98a`）、`redis:7.4.1`（`bb142a9`）。在远程执行 `bash prod/run.sh`，完整回显在 `prod/raw-prod.txt`。脚本只创建网络 `cap171c-net` 与容器 `cap171c-etcd1/2/3`、`cap171c-redis-m/r`；分区用 `docker network disconnect` 与 `REPLICAOF NO ONE` 制造，恢复用 `docker network connect --ip` 与重新 `REPLICAOF`，**没有删除任何远程容器、镜像、卷、网络、目录或数据**。

关键四幕：

```text
分区前：三节点 etcd 都读到 balance 100；Redis 主/从都读到 100
CP 侧：摘掉 etcd3 网络 → put 报 Error: etcdserver: request timed out；
       默认线性一致 get 报 Error: context deadline exceeded；
       显式 --consistency=s 仍能读到旧值 100；多数派写 200 后 etcd3 恢复网络追到 200
AP 侧：从库脱离复制流（role:master）继续服务；主库写 200，隔离副本仍回答 100
可退：从库重新挂回主库（role:slave）读到 200；etcd3 恢复网络后读到 200
```

口径边界：Redis 实验只演示「一侧继续服务、读到旧值」，不声称 Redis 主从是完整的 AP 系统；少数派能不能写、冲突怎么收拾，是 17.3 的主题。etcd 的 serializable 读是显式降级选项，默认线性一致读同样会失败——不要把「能读旧值」当成 etcd 的默认姿态。

## 与正文的关系

正文只贴理解所需的最小片段：原理版四行账对应 `main.go` 的 `[1]`–`[4]`；生产版四幕对应 `prod/run.sh` 的第 3/5/6/9/10 步。两层用同一组输入 `balance: 100 → 200`：原理版是算例，生产版是真实组件回显，数字口径分别在正文说明。
