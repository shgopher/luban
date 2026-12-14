# 23.1 物理时钟与漂移：可复跑示例

对应节：[23.1 物理时钟与漂移](../../../v2/L1-分布式原理/23-时间、顺序与因果/23.1-物理时钟与漂移.md)

## 环境

远程 Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic，clocksource `kvm-clock`，Go 1.24.5，systemd-timesyncd 正在同步 `ntp.ubuntu.com`。环境回显见 `raw.txt` 第 1-10 行。

## 跑法

```bash
# 原理版：任意装了 Go 1.20+ 的机器都能跑，不依赖 NTP 服务
go run main.go

# 生产版：Linux + systemd-timesyncd，只读查询，不改任何配置
timedatectl timesync-status
cat /sys/devices/system/clocksource/clocksource0/current_clocksource
date -u +%Y-%m-%dT%H:%M:%S.%N
```

完整原始回显：`raw.txt`。

## 关键回显

- `Frequency: +6.101ppm`：本机频率偏差，换算一天约 `6.101 × 86400 / 1e6 = 0.527s`。
- `Offset: +48us`、`Delay: 13.612ms`、`Root distance: 4.729ms`：跨机毫秒级比较不可靠的实测依据。
- `elapsed (monotonic): 150.470167ms` 与 `elapsed (wall only): 150.50917ms`：同一进程内两种读数都递增，但只有前者带单调分量。
- `elapsed (simulated step-back): -1.84949083s`：把后一个真实采集的墙钟值人为减 2 秒，**模拟**一次校时回拨；没有改系统时钟，负数是用真实样本构造出来的，不是本机真的发生了回拨。
- `Failed to set time: Automatic time synchronization is enabled`：NTP 开启时手工改时间的真实失败回显，说明墙钟为什么“跳”不归应用控制。

## 浮动说明

`Frequency` / `Offset` / `Delay` / `Jitter` / `Packet count` 随机器、网络与同步时间变化，不能照抄；一天误差按当次 `Frequency` 现场换算。`main.go` 里的 `150ms` 睡眠是固定值，但纳秒尾数每次不同。

## 可退

示例只读系统时钟状态，未修改 NTP 配置与系统时间，无需回退。第三段负数由代码里的 `Add(-2 * time.Second)` 构造，删掉该行即可恢复只做正常测量的程序。
