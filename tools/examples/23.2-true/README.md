# 23.2 NTP 与 TrueTime · 示例区

对应节：[23.2 NTP 与 TrueTime](../../../v2/L1-分布式原理/23-时间、顺序与因果/23.2-NTP与TrueTime.md)。

两层演示并列：

- **原理版**：纯 Go，不连 NTP，只用「漂移 × 周期」算出 ε、构造区间、真实睡满 2ε，回答「它怎么动」。
- **生产版**：读真实 chrony 4.5 的 `chronyc -n tracking` 回显，用根离散度算 ε，含两条真实失败路径与可退开关，回答「它怎么上线」。

## 环境

- 本机：macOS / Go 1.27.1 / Docker 29.9.2。
- 时间源与客户端：Ubuntu 24.04 容器 + chrony 4.5（`chronyd (chrony) version 4.5`），跑在自建 bridge 网络 `luban232-net`。
- 远程交叉验证：root@189.24.91.75 / Go 1.24.5（本机临时不可达时以本机为准，见下）。
- chrony 用 `-x` 启动：只测量、不改写宿主系统时钟，保证可退。

## 原理版

```bash
cd principle && go run main.go
```

真实回显见 `raw/principle-raw.txt`：

```text
漂移 = 100ppm（每走 1 秒最多偏 0.0001 秒）
同步周期 | 最大误差 ε | 提交等待 2ε
       8s |      800µs | 1.6ms
     1m4s |      6.4ms | 12.8ms
     5m0s |       30ms | 60ms

提交戳 s = start.latest；需等 2ε = 1.6ms，实际睡了 1.754ms
等待后 end.earliest(19:53:09.767321) >= s(19:53:09.767166) ? true
```

要点：ε = 漂移 × 周期；`800µs / 6.4ms / 30ms` 是手算直算结果，程序按同一公式算出；提交等待 `2ε` 让下一个事务的 `earliest` 越过提交戳 `s`，顺序得证。实际睡眠 `1.754ms` 略大于 1.6ms 是调度开销，属正常浮动。

## 生产版

前置：Docker；本仓库镜像 `luban232-chrony:4.5`（Dockerfile 见 `conf/README` 段或按下方重建）。

```bash
# 0 构建镜像（一次性）
docker build -t luban232-chrony:4.5 -f conf/Dockerfile .

# 1 起网络与时间源 + 客户端（配置全文见 conf/）
docker network create luban232-net
docker run -d --name luban232-ntpserver --network luban232-net \
  -v $PWD/conf/server.conf:/etc/chrony/chrony.conf:ro luban232-chrony:4.5 \
  chronyd -d -x -f /etc/chrony/chrony.conf
docker run -d --name luban232-ntpclient --network luban232-net \
  -v $PWD/conf/client.conf:/etc/chrony/chrony.conf:ro luban232-chrony:4.5 \
  chronyd -d -x -f /etc/chrony/chrony.conf

# 2 采集真实回显（约等 15s 收敛）
docker exec luban232-ntpclient chronyc -n sources -v
docker exec luban232-ntpclient chronyc -n tracking
docker exec luban232-badclient chronyc -n tracking   # 源不可达那份，见 conf/README

# 3 跑生产版（把 tracking 回显存成 raw/*.txt 后）
cd production && go build -o /tmp/luban232-prod .
/tmp/luban232-prod -f ../raw/chrony-tracking-normal.txt -budget 1ms          # 正常，rc=0
/tmp/luban232-prod -f ../raw/chrony-tracking-unreachable.txt -budget 1ms     # 失败1，rc=2
/tmp/luban232-prod -f ../raw/chrony-tracking-normal.txt -budget 10us         # 失败2，rc=3
/tmp/luban232-prod -f ../raw/chrony-tracking-normal.txt -budget 1ms -dry-run # 可退，rc=0
```

> 退出码要用编译后的二进制取：`go run` 会把 `os.Exit(2/3)` 包成 shell rc=1 并多打一行 `exit status`，看不出真实码。

真实回显见 `raw/`：

| 文件 | 内容 | rc |
|---|---|---|
| `prod-normal-raw.txt` | ε=213µs < 1ms，等 2ε 后提交 | 0 |
| `prod-unreachable-raw.txt` | Leap=Not synchronised，拒绝提交 | 2 |
| `prod-budget-raw.txt` | ε=213µs 超过 10µs 预算，拒绝提交 | 3 |
| `prod-dryrun-raw.txt` | 只算不睡，可退 | 0 |
| `chrony-tracking-normal.txt` | 真实同步 tracking 回显 | — |
| `chrony-tracking-unreachable.txt` | 真实未同步 tracking 回显 | — |
| `chrony-sources-normal.txt` / `chrony-sources-unreachable.txt` | 源状态回显 | — |

## ε 公式

```text
ε = 根离散度 + |系统偏移| + 偏斜 × 同步间隔
  = 0.000097679s + 0.000078970s + 2.251ppm × 16.2s ≈ 213µs
```

第三项补的是「距下次同步前」的漂移，避免低估 ε。两项来源不同：原理版写死成「漂移 × 周期」，生产版读 chrony 实测；拿到 ε 之后构造区间、等 2ε 的逻辑相同。

## 浮动说明

- ε 随当时网络轻微浮动，`213µs` 是采集当时那一组回显算出的数，复跑会有几微秒差异；判定与退出码不变。
- 提交等待的真实睡眠略大于理论 2ε，差值来自 Go 调度与系统负载。
- 原理版时间戳里的时分秒随运行时刻变化，看的是「等待后 earliest ≥ s」这个关系，不是具体时刻。

## 清理

只创建、不修改系统原有配置：

```bash
docker stop luban232-ntpclient luban232-ntpserver luban232-badclient 2>/dev/null
docker rm luban232-ntpclient luban232-ntpserver luban232-badclient 2>/dev/null
docker network rm luban232-net 2>/dev/null
```

## 远程交叉验证

本机 Go 1.27.1 与远程 root@189.24.91.75 的 Go 1.24.5 交叉验证完成：原理版输出格式一致（只有睡眠耗时与时间戳随机器浮动）；生产版正常 / 未同步 / 超预算三场景输出**逐字一致**（`diff` 无差异），退出码同为 0 / 2 / 3。两端 `go vet` 两份源码均 0 错误。中途 SSH 曾临时超时一次，重试后恢复（项目日志有同类记录）。远程只在 `/tmp/luban232-remote/` 新建目录同步源码，未删任何既有对象；用户提供的口令未使用、未落盘，走既有公钥。
