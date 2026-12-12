# 50.0-prometheus-basics

对应正文：[50.0 Prometheus 上手：抓取、PromQL 与告警规则](../../../v2/L4-组件与技术/50-可观测性/50.0-Prometheus上手.md)。

实测环境：Ubuntu 24.04.1 LTS / x86_64 / 1 vCPU / 2G 内存 / Go 1.22.2。
实测版本：Prometheus **3.5.0**、Grafana **13.4.0**（与 50.4 度量的 3.5.0 同版）。
实测日期：2026-12-12，全部输出逐字留存于 [raw.txt](raw.txt)。

## 目录

```
principle/main.go            原理版：一个进程演三个角色（暴露/抓取/查询），约 60 行
demo-target/main.go          生产版被抓目标：最小 /metrics 导出器（无第三方依赖）
configs/prometheus.yml       抓取配置（抓自己 + 抓 demo）
configs/rules.yml            一条记录规则 + 一条告警规则
configs/prometheus.service   systemd 单元（MemoryMax=384M）
configs/demo-target.service  systemd 单元（MemoryMax=64M）
configs/grafana.service      systemd 单元（口令经环境变量注入）
configs/prometheus-datasource.yml  Grafana 数据源自动注册（provisioning）
run.sh                       一条命令起环境 / 一条命令全部退掉
raw.txt                      实测原始输出（十段，见下）
```

## 跑法

在一台干净的 Ubuntu 24.04 机器上（root）：

```bash
export GF_PASS=你给Grafana定的口令   # 不落到任何文件
bash run.sh          # 装 + 起 + 连 + 验，逐步打印真实回显
bash run.sh down     # 全部清理并验证端口关闭
```

原理版单独跑（任何有 Go 的机器都行，不需要 Prometheus）：

```bash
cd principle && go mod init principle && go build -o principle-bin main.go && ./principle-bin &
curl -s 127.0.0.1:9091/hit    # 多敲几次，终端看 rate 输出
```

## raw.txt 的十段内容

一、原理版真实输出与手算对账　二、下载与 sha256 校验　三、promtool 配置检查
四、systemd 启动与就绪检查　五、targets API 两目标 up　六、PromQL 与记录规则查询
七、告警 pending → firing → 解除　八、三条失败路径真实报错　九、Grafana 安装与查询　十、退与验证

## 哪些数会漂

- `rate(demo_requests_total[1m])` 的值（0.221/0.235/0.311…）：带外推修正，且随打点节奏变化，同量级即对。
- 记录规则与手算 rate 的差值（0.235 vs 0.221）：来自两次求值时刻不同（各 5 秒算一次）。
- 告警 pending→firing 的等待时长：等于规则里的 `for: 30s` 加一个评估周期，改 `for` 就变。
- Grafana 首次启动到 API 就绪的时长：实测 30~60 秒（建库迁表），机器慢会更久。
- 时间戳（`@[1797073…]`）与哈希、文件大小（115 MB / 470 MB tarball）：仅本次实测值。

## 已知坑（正文都有真实报错）

1. `promtool query` 的地址必须带 `http://` 前缀，否则 `unsupported protocol scheme`。
2. 端口被占：`listen tcp :9091: bind: address already in use`；清残留进程别用 `pkill -f`（会误杀自己的会话）。
3. Docker 挂载宿主机上不存在的文件会被静默建成目录，Grafana 报 `is a directory`；本节 Grafana 走二进制 + systemd，避开了这条路。
4. `up` 变 0 后看板不是空白而是旧值拖尾；告警 `for` 满期才 firing。
