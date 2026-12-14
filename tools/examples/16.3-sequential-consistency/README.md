# 16.3 顺序一致性示例区

对应节：[16.3 顺序一致性：全序、实时顺序、可组合性](../../../v2/L1-分布式原理/16-一致性模型/16.3-顺序一致性.md)。

两个独立实验：

1. **原理版**：纯 Go 判定器，枚举尊重程序顺序的排列，检查顺序一致与线性一致；不联网、不取时间、不用随机数。
2. **生产版**：etcd 3.5.16 三节点，把其中一个成员从集群网断开后，对比本地读、默认读和 revision 护栏，含可退。

两组输入不同：原理版用固定的六段历史和一个跨对象反例，生产版用远程 Docker 里的真实写读与超时；正文已写明不能互相套用。

## 原理版

前置：本机 Go 1.27.1；远程复核用 Linux Go 1.24.5。

```sh
cd tools/examples/16.3-sequential-consistency
go run main.go | tee raw.txt
go vet main.go
```

真实回显见 [raw.txt](raw.txt)，远程回显见 [raw-remote.txt](raw-remote.txt)，两端 `diff` 无输出。`op` 的 `start`/`end` 是人为固定的整数时刻，只用来表达「不重叠」；判定器不会拿它们当墙上时钟。

手算口径：以 H2 为例，两个进程各一个操作，尊重程序顺序的排列共 2 种；按单副本语义重放，只有「读 x=0 → 写 x=1」合法，所以 SC=1；再加实时顺序（写在时刻 1 返回、读在时刻 2 发起），唯一合法的 SC 排列被排除，所以 LIN=0。

## 生产版

前置：Docker 29.10.2（远程），镜像 `quay.io/coreos/etcd:v3.5.16`。实验在远程 `root@189.24.91.75` 上完成。

```sh
scp prod/run.sh root@189.24.91.75:/tmp/luban163c-run.sh
ssh root@189.24.91.75 'bash /tmp/luban163c-run.sh'
```

脚本只创建网络 `luban163c-c-net`、`luban163c-x-net` 与容器 `luban163c-e1`、`luban163c-e2`、`luban163c-e3`；所有成员用静态 IP，避开容器内 DNS 解析。脚本不删除任何容器、镜像、网络、目录或数据。重跑请换一套容器名、网络名与网段，避免端口和静态 IP 冲突。

完整回显见 [prod/raw-prod.txt](prod/raw-prod.txt)：

- 正常时写 `v1`、本地读也是 `v1`。
- 断开 `e3` 的集群网后，`e1`/`e2` 仍写成功，`Revision=3`；`e3` 本地读仍是 `v1`。
- 同一节点默认读 2 秒后报 `context deadline exceeded`；带 `--rev=3` 的本地读报 `required revision is a future revision`。
- 接回集群网后，本地读和默认读都返回 `v2`。

口径提醒：etcd 官方对 serializable 读的承诺是「本地服务、可能陈旧、无需共识」，不是跨客户端的顺序一致性认证。同一客户端换节点读到更旧的值会违反程序顺序，需要 revision 或会话保证补上。
