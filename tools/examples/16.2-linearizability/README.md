# 16.2 线性一致性 · 示例区

对应节：[16.2 线性一致性](../../../v2/L1-分布式原理/16-一致性模型/16.2-线性一致性.md)

## 原理版：五段历史的判定器 + 一次往返的吞吐账

纯 Go 标准库，固定整数刻度，不取时间、不用随机数。

```bash
cd tools/examples/16.2-linearizability/principle
GO111MODULE=off go run main.go        # 输出见 raw-local.txt
GO111MODULE=off go vet main.go
```

真实回显见 `principle/raw-local.txt`（本机 go1.27.1/darwin）与 `principle/raw-remote.txt`（远程 go1.24.5/linux），两端逐字一致，sha1 `6a7342b7b47b5ed86fbd0a8084a53194c30c2dde`。

- 判定器对 H1–H5 分别枚举全序：`rt=true` 检查线性一致（尊重实时顺序与程序顺序），`rt=false` 检查顺序一致（只尊重程序顺序）。
- 吞吐账按「一次操作付一次 RTT」计算：`串行上限 = 1000 / RTT(ms)`，`1000 路流水线上限 = 串行上限 × 1000`。这是上界估算，不含排队、落盘与批处理收益。

## 生产版：etcd 3.5.16 三节点，隔离 follower 后对照两种读

镜像：`quay.io/coreos/etcd:v3.5.16`（两端镜像 ID `d967d98a12dc`）。

```bash
# 远程（或任意有 Docker 的 Linux 主机）
scp -o BatchMode=yes prod/run.sh root@<host>:/tmp/luban162-verify/prod/run.sh
ssh -o BatchMode=yes root@<host> 'chmod +x /tmp/luban162-verify/prod/run.sh && /tmp/luban162-verify/prod/run.sh'
```

真实回显见 `prod/raw-prod-remote.txt`。关键业务行：

| 时刻 | 命令 | 结果 |
|---|---|---|
| 分区前 | e2 `get price --consistency=s` | `42` |
| 隔离 e2 后写 43 | e1 `put price 43` | `OK`（e1+e3 仍是多数派） |
| 隔离期间 | e1 `get price --consistency=l` | `43` |
| 隔离期间 | e2 `get price --consistency=s` | `42`（陈旧） |
| 隔离期间 | e2 `get price --consistency=l` | `Error: context deadline exceeded` |
| 重新联网后 | e2 两种读 | 都回到 `43` |
| 收尾 | e1 `put price 42` | key 写回实验前的值 |

**浮动说明**：`endpoint health` 的耗时、etcd 客户端告警里的 `ts` 与内存地址每次不同，判据只看返回值；其余业务行固定。

**环境坑**：该镜像没有 `sh`，`docker run` 必须显式给完整命令 `/usr/local/bin/etcd ...`；`docker exec` 也要直接调 `/usr/local/bin/etcdctl`，不能写 `sh -c`。镜像 `Cmd` 默认是 `/usr/local/bin/etcd`，把 `--name` 直接跟在镜像后面会覆盖 `Cmd`，报 `--name: executable file not found`。

**资源边界**：脚本只新建 `luban162c-net`（172.39.64.0/24）与 `luban162c-e1/e2/e3` 三个容器，结束时恢复网络与 key；不删除任何既有容器、镜像、卷、网络或文件。此前两次失败尝试留下的 `luban162-net`、`luban162b-net` 与 `luban162-e1`、`luban162b-e1/e2/e3` 也原样保留，未删除。
