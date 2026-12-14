# 16.1 严格一致性 · 示例区

对应节：[16.1 严格一致性](../../../v2/L1-分布式原理/16-一致性模型/16.1-严格一致性.md)。

这一节证明严格一致不可实现，用两组程序把「不可实现」落到能复跑的数字上：

1. **原理版**（`principle/main.go`）：不联网、不取当前时间、不用随机数，纯算三笔账——光在光纤里的传播下界、石英钟一天漂移多少、时钟误差大于写间隔时能否定序。
2. **生产版**（`prod/main.go`）：在两台真实机器上量出两个物理证据——本机到远程的 TCP 往返时延（RTT），以及一次跨机「读时钟」能得到的不确定窗口。

## 跑法

前置：本机 Go（示例用 1.27.1），远程一台可公钥免密登录的 Linux（示例用 1.24.5）；生产版还需要远程开放一个 TCP 端口用于测 RTT，示例用 SSH 的 22。

```bash
# 原理版：本机
cd principle && go run main.go > raw.txt        # 单文件，无需 go.mod

# 原理版：远程复核（把源码传过去，逐字比对）
scp principle/main.go root@<远程>:/tmp/luban161-verify-20261214/main.go
ssh root@<远程> 'cd /tmp/luban161-verify-20261214 && GO111MODULE=off go run main.go' > principle/raw-remote.txt
diff principle/raw.txt principle/raw-remote.txt  # 无输出 = 逐字一致

# 生产版：本机（按你的远程地址改参数）
cd prod
go run main.go -addr <远程>:22 -sshhost <远程> -n 5
go run main.go -fail refused    # 失败路径 1：连接被拒
go run main.go -fail timeout    # 失败路径 2：不可达超时
```

只做只读测量：不创建进程 / 容器、不修改系统配置，跑完即结束，无需回滚。远程只在 `/tmp/luban161-verify-20261214/` 新建目录并传源码，未删除远程任何内容；口令未使用、未落盘，全程公钥 BatchMode。

## 真实输出

`principle/raw.txt`（本机 go1.27.1/darwin）与 `principle/raw-remote.txt`（远程 go1.24.5/linux）逐字一致，`diff` 无输出：

```
链路                距离km   单向ms   往返ms
同城                      50     0.25     0.50
北京–上海                 1067     5.33    10.67
纽约–伦敦                 5570    27.85    55.70
中国–美国西海岸             11000    55.00   110.00

石英钟 25 ppm：一天漂移 2160 ms = 2.160 s
...
```

`prod/raw-prod.txt`（本机 -> 189.24.91.75，真实回显）：

```
RTT：最小 146.391 / 平均 176.563 / 最大 246.899 ms
单向传播下界 >= RTT/2 = 73.195 ms（严格一致要求这个值为 0）
本机夹逼区间：[...]，宽度 2022.703 ms
```

## 哪些数会漂

- 原理版的数字全部由固定输入算出，**两端逐字一致**，不会漂；改 `cFiber` / `ppm` 常数才会变。
- 生产版的 RTT、夹逼区间宽度、wall clock 差值**每次都不同**，取决于链路负载与 SSH 握手耗时；正文只引用本次回显，`raw-prod.txt` 是原始记录。RTT 量级（百毫秒级）稳定，具体小数不稳。
- 「远程 wall clock - 本机区间中点」包含 SSH 连接与远程执行开销，读数时刻落在往返区间内某点；它是一次具体测量的读数，不是两端时钟的固定偏差，不要当成常量引用。
