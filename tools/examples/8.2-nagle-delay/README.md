# 8.2 拥塞控制、Nagle 与延迟 — 示例区

对应正文：[8.2 拥塞控制、Nagle 与延迟](../../v2/L0-运行时底座/8-网络/8.2-拥塞控制-Nagle与延迟.md)

## 原理版（`principle/`）

四笔账用整数算清，不联网、不读时间、不用随机数：慢启动 10 MSS 起步每 RTT 翻倍、BDP=带宽×RTT、吞吐=窗口/RTT、Mathis 丢包上限 ∝1/√p。

- 跑法：`cd principle && go run .`（`go.mod` 已钉 `go 1.22`，标准库无外部依赖）
- 真实输出：`raw/principle-local.txt`（本机 Go1.27.1/darwin）与 `raw/principle-remote-20261214.txt`（远程 Ubuntu24.04.1/Go1.24.5）**逐字一致**，sha1 均 `e8944443df0a78d2a6269656089b6c6004167322`
- 关键数字：单窗口到 1MB 需 7 RTT=700ms；1Gbps×100ms 的 BDP=12.5MB；64KB 窗口在 100ms RTT 下只有 5.2Mbps；丢包率 0.01%→1% 吞吐从 14.25 掉到 1.42Mbps

## 生产版（`prod/`）

在远程 Ubuntu 24.04.1（内核 6.8、Go 1.24.5）上用 `ip netns` + veth + `tc netem delay 20ms` 造 40ms RTT，服务端只收不回（无数据可捎带 ACK），暖场耗尽 Linux QuickAck 后复现 Nagle + 延迟确认连招。

- 跑法：`scp prod/{nagle.go,run.sh} <host>:/tmp/ && ssh <host> 'bash /tmp/run.sh'`（需 root + `cap_net_admin`）
- 真实回显：`raw/prod-remote-20261214.txt`（46 行）
- 可复跑结论：
  - CASE A（两次写 + Nagle）：服务端观测第 21/22 字节到达间隔 **91ms**
  - CASE B（关 Nagle）：同一间隔 **0–1ms**
  - tcpdump 抓包：`seq 21:22` 发出后隔 **41ms** 才收到 ACK（延迟确认定时器），`seq 22:23` 紧随 ACK 之后
  - 三轮复跑：Nagle 侧 20/95/21ms，关 Nagle 侧恒 0ms（**绝对值随延迟确认定时器相位与 RTT 抖动漂移，可复跑的是「开 Nagle 有间隔、关 Nagle 归零」这一对差异**）
  - 失败路径：连接被拒 `F1_EXIT=2`、非法 mode `F2_EXIT=4`、参数不足 `F3_EXIT=64`
  - 拥塞控制：cubic → reno → 还原 cubic，全程实测；`AVAIL=reno cubic`

## 浮动说明

- 生产版 GAP 毫秒数、RTT_PING（53–60ms）每次跑会漂，取决于延迟确认定时器相位、netem 队列与主机负载；判据是「Nagle 模式 GAP 恒 > 0、关 Nagle 恒 ≈ 0、两者差 ≥ 一个数量级」。
- 原理版无浮点时序，输出完全确定，两端逐字一致。

## 边界与安全

- 脚本只在自建 `netns`/`/root/luban82-*` 内写文件、建 veth，退出时停自建进程、删自建 netns、把拥塞控制改回原值；**不删除任何既有文件、目录、进程或网络对象**。
- 服务端 `只收不回` 是为了强制走延迟确认定时器；真实请求-响应协议里服务端会回数据，ACK 走捎带，是否触发连招取决于「回写前是否先读满一个包」。
