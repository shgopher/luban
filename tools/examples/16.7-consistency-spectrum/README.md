# 16.7-consistency-spectrum：一致性模型谱系图

[16.7 一致性模型谱系图](../../../v2/L1-分布式原理/16-一致性模型/16.7-一致性模型谱系图.md) 的配套代码：原理版用纯 Go 枚举同一段历史的全部候选全序，判定「顺序一致通过、线性一致打回」；生产版在远程 Linux 上用 etcd 3.5.16 三节点，对照孤立节点上的线性一致读超时、写失败与 serializable 旧值读。

## 原理版：同一段历史，两种判定

```bash
cd principle
GO111MODULE=off go run main.go
```

输入固定为三个操作：`P1` 在时间 1–2 写 `x=1`，`P2` 在时间 3–4 读 `x=0`，`P1` 在时间 5–6 读 `x=1`。程序枚举 3! = 6 条全序，分别按「只尊重程序序」和「还要尊重实时序」过滤，再用最后一次写的值核对每次读。完整回显见 `principle/raw-local.txt` 与 `principle/raw-remote.txt`，本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 逐字一致：

```text
线性一致这一层：实时序=true 全序=true 因果序=true 事务原子=false
顺序一致：通过，候选全序 R2(x)=0 → W(x=1) → R1(x)=1
线性一致：打回，没有同时满足实时序与读值的全序（R2 应读到 1，实际读到 0）
```

不会漂：输入是写死的整数，枚举顺序也是写死的；换一组历史要改 `main.go` 里的 `ops`。

## 生产版：etcd 的两种读在分区下的真实分叉

```bash
bash prod/run.sh
```

前置：远程 Linux（Ubuntu 24.04，Docker 29.10.2，Go 1.24.5），镜像 `quay.io/coreos/etcd:v3.5.16` 已在本地。脚本只创建 `luban167-net` 与 `luban167-etcd{1,2,3}` 容器、编译客户端并改演示 key `order:7`；断开的节点在脚本末尾接回，不执行 `docker rm` / `docker network rm`，不删除任何已有内容。若 `172.38.76.0/24` 与既有网络冲突，先改脚本里的 `SUB` 与 `IP1..IP3` 再跑。客户端用 `http://127.0.0.1:2379` 走容器内回路：断网后宿主端口映射消失，但容器内的 etcd 仍在服务本地读。

真实回显：`prod/raw-prod-remote.txt`（Go 客户端）与 `prod/raw-etcdctl-remote.txt`（etcdctl 交叉验证，另一组演示值：多数派写 `DELIVERED`，孤立节点停在 `SHIPPED`；stderr 的重试告警与 stdout 在文件里有缓冲顺序差，命令与结论按正文排列）。关键几行：

```text
PUT(quorum) order:7=CREATED → OK
GET(linearizable) order:7 → CREATED
GET(serializable) order:7 → CREATED

PUT(quorum) order:7=PAID → OK                 # etcd2，多数派侧
GET(linearizable) order:7 → PAID              # etcd2，多数派侧
GET(linearizable) order:7 → ERROR: context deadline exceeded   # 孤立 etcd1
PUT(quorum) order:7=CANCEL-shanghai → ERROR: context deadline exceeded
GET(serializable) order:7 → CREATED           # 孤立 etcd1，旧值

GET(linearizable) order:7 → PAID              # etcd1 接回并追平后
```

可退：`docker network connect --ip 172.38.76.11 luban167-net luban167-etcd1` 把节点接回（脚本已做）；若只想停掉实验，执行 `docker stop luban167-etcd1 luban167-etcd2 luban167-etcd3`，容器与数据保留，可 `docker start` 恢复。

会漂的部分：三节点健康检查的 `took = …ms` 每次不同；grpc 超时错误文案随 etcd 客户端版本变化，这里钉死 `v3.5.16`。`CREATED` / `PAID` / `CANCEL-shanghai` 是演示状态字符串，不代表任何真实业务系统。
