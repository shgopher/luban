# 10.7-ec：EC 与副本的空间账、重建账和真实分片

[10.7 纠删码与副本的取舍：空间开销、重建代价、故障域](../../../v2/L0-运行时底座/10-存储基础设施/10.7-纠删码与副本的取舍.md) 的配套代码。三层各自独立：算例（完整参数扫描）、原理版（标准库手算）、生产版（真实纠删码库 + 真实文件）。

## 1. 完整算例（原有参数扫描）

```bash
cd tools/examples/10.7-ec
go run .
```

输出四组：参数扫描、重建代价、小对象账、随机写放大。原始回显在 `raw/calc-local.txt`（go1.27.1 / darwin/arm64，sha1 `ac5c8855f25e013c90d5d8539ba3be0c5a1a3792`）。节选：

```text
EC 8+3 | 1.375 | 1408.0 | 3 | 16.0 | 8 | 128 | 8x
3 副本 | 3.000 | 3072.0 | 2 | 128.0 | 1 | 128 | 1x
```

## 2. 原理版（无依赖，两端逐字一致）

```bash
cd tools/examples/10.7-ec/principle
go run .
```

先用一次按位异或展示「校验块怎么救回数据块」，再算 1PB 的 11/8 空间开销、16MiB 分片和 3.67 倍修复流量。本机 go1.27.1 / darwin/arm64 与远程 go1.24.5 / Ubuntu 24.04.1 的 stdout 逐字一致：

```text
编码：a=1010 b=0110 → 校验 p=a^b=1100
坏掉 b：b=a^p=0110，原值 b=0110，相同=true
空间开销=(k+m)/k=11/8=1.375；1PB 实存 1408TB（3 副本 3072TB）
条带切块=128/8=16MiB/块；8 数据块 + 3 校验块 = 11 块
修 1 块：副本读 1 块 128MiB；EC 读 8 块 128MiB = 8 倍字节
年修复读(1%故障)：副本 30.72TB，EC 112.64TB = 3.67 倍
```

回显存 `raw/local-principle.txt` 与 `raw/remote-principle.txt`，两者 sha1 均为 `8687c177aa62940c0b4db23ef1ba824d06789cf0`。

## 3. 生产版（真实组件）

依赖钉死：`github.com/klauspost/reedsolomon v1.14.2`，间接依赖 `cpuid/v2 v2.3.0`、`x/sys v0.30.0`，见 `prod/go.mod`。验证环境：Ubuntu 24.04.1、Go 1.24.5、sha256sum 9.4（GNU coreutils）。

```bash
cd tools/examples/10.7-ec/prod
go build -o ecdemo .
./ecdemo encode src.bin data 8 3
./ecdemo verify data 8 3
./ecdemo rebuild data rebuilt.bin 8 3
```

一键跑完四条路径（含两条失败、一条静默坏块、一次回滚）：

```bash
bash run.sh
```

`run.sh` 只在自建目录 `/root/luban-10.7-verify-20261214/run-final/` 内创建和移动文件，不改动目录外的系统配置，也不删除远程任何既有内容。真实回显在 `raw/remote-20261214.txt`，sha1 `daa0e197873aa10f5f17fedf36a05f5a1a5f182e`。判据：

```text
stored/src = 184549376 / 134217728 = 1.375
坏 2 块：available=9/11 → identical=true，exit=0
坏 4 块：available=7/11 → too few shards given，exit=2
静默坏块：verify=false，exit=3；改名后 rebuild → identical=true，exit=0
回滚：cp -a backup/. data/ → verify=true，exit=0
```

源文件与 SHA-256 由 `/dev/urandom` 生成，每次不同；上面这些比值、块数、退出码和 `identical=true` 才是不随机器漂移的判据。

## 未验证

跨机架 / 跨可用区布局、真实云账单、前台业务尾延迟、CPU 解码耗时：需要多节点集群和真实负载，当前环境不具备条件，未在正文写数字。
