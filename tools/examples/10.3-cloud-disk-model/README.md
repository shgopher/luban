# 10.3-cloud-disk-model：云盘三数的原理账与真机实测

[10.3 云盘性能模型：IOPS、吞吐、延迟](../../../v2/L0-运行时底座/10-存储基础设施/10.3-云盘性能模型.md) 的配套代码。原理版只做四则运算，任何机器跑出来逐字一致；生产版用真实 fio 在远程 Ubuntu 云盘上量三组访问模式。

## 原理版：给规格，反推先撞哪堵墙

```bash
cd tools/examples/10.3-cloud-disk-model
go run ./principle
```

固定规格为 IOPS 上限 20000、吞吐上限 500MB/s、空载延迟 0.20ms；不读本机硬件。输出：

```text
规格：20000 IOPS / 500 MB/s / 空载延迟 0.20ms
 4KB QD=1  IOPS=5000   吞吐=  19.5MB/s 延迟=0.20ms 先撞=队列深度
 4KB QD=32 IOPS=20000  吞吐=  78.1MB/s 延迟=1.60ms 先撞=IOPS
16KB QD=32 IOPS=20000  吞吐= 312.5MB/s 延迟=1.60ms 先撞=IOPS
64KB QD=32 IOPS=8000   吞吐= 500.0MB/s 延迟=4.00ms 先撞=带宽
B*=25.6KB  跑满 20000 IOPS 最少 QD=4
目标20000/64KB/QD32 → IOPS=8000 吞吐=500.0MB/s 延迟=4.00ms 先撞=带宽
```

手算：平衡块大小 B* = 500×1024÷20000 = 25.6KB；4KB/QD=1 时队列只供 1÷0.0002=5000 IOPS，小于规格 20000，先撞队列深度；4KB/QD=32 队列供 160000，被规格 20000 截断；64KB 时带宽换算 500×1024÷64=8000 IOPS，低于规格，先撞带宽。本机 Go 1.27.1（darwin/arm64）与远程 Go 1.24.5（linux/amd64）输出 sha1 均为 `4a97cce0844b114dc885598fe2628c001094d5c8`，原始回显见 `raw/principle-local.txt` / `raw/principle-remote.txt`。

## 生产版：真实 fio 量三堵墙

远程环境：Ubuntu 24.04.1 LTS、内核 6.8.0-48-generic、fio 3.36、1 vCPU、测试文件 256MB。跑法（在自建目录里操作，程序不删除任何已有文件）：

```bash
ssh root@<host> 'mkdir -p /root/luban-10.3-verify-20261214/prod'
scp -r tools/examples/10.3-cloud-disk-model/. root@<host>:/root/luban-10.3-verify-20261214/
ssh root@<host> 'bash /root/luban-10.3-verify-20261214/prod/run.sh'
```

三组真实回显（`raw/remote-fio.txt`，sha1 `a1231030cecbdcd1ec8d96b4b30359b2310a581e`）：

| 模式 | IOPS | 吞吐 | 延迟均值 | clat_p50 | clat_p99 | 读出的结论 |
|---|---|---|---|---|---|---|
| 4K 随机读 QD=1 | 2999.13 | 11.7MB/s | 0.331ms | 0.002ms | 0.004ms | 单线程被延迟卡住 |
| 4K 随机读 QD=32 | 3690.79 | 14.4MB/s | 8.644ms | 2.867ms | 67.633ms | IOPS 涨约两成，延迟涨 26 倍 |
| 1M 顺序读 QD=32 | 290.84 | 290.8MB/s | 108.575ms | 94.896ms | 312.476ms | IOPS 掉到 1/12，吞吐反涨 20 倍 |

## 可复现判据与浮动说明

- **不同机器上绝对值会漂**：这是 1 vCPU 的共享云主机，与规格表里 20000 IOPS 的盘型不是一类；两组数据不混用。判据是**同一环境内的横向关系**：块从 4KB 换到 1MB，IOPS 掉了、吞吐涨了，说明先后撞的是两堵不同的墙。
- **QD 不是越大越好**：QD 从 1 加到 32，IOPS 只涨约两成，延迟均值从 0.331ms 涨到 8.644ms，P99 到 67.633ms。Little 定律保均值不保尾部。
- **fio 默认 sync 引擎会吞掉 iodepth**：不写 `--ioengine=libaio` 时 fio 打印 `queue depth will be capped at 1`，压出来的「QD=32」其实是 QD=1。
- **失败路径**：非法 `--rw` 退出码 1 报 `fio: failed parsing rw=notarealmode`；非法 `--ioengine` 退出码 1 报 `fio: engine no_such_engine not loadable`。`--parse-only` 只解析不跑，退出码 0，用于回退前的 dry run。
- **测试文件保留**：`fio.test`（256MB）与三组 `.json`/`.err` 留在远程自建目录供复核；不调用删除，清理需人工确认。

## 参数出处

- 规格三组数（20000 IOPS / 500MB/s / 0.20ms）是公开量级示例，用于手算；不是远程这台云盘的真实规格。
- fio 3.36 由 Ubuntu 24.04.1 官方源安装（`apt-get install -y fio`），版本已在本目录回显中钉死。
