# 43.9 存储与索引 —— 示例区

这一节讲消息队列的存储主线：**只追加的日志 + 一层索引**。示例区包含一个原理版和两个生产版，全部可复跑。

## 目录结构

```
43.9-storage-index/
├── principle/          原理版：稀疏 vs 稠密索引（纯 Go，不依赖任何中间件）
│   └── main.go
├── compress/           生产版辅助：Kafka「按批压缩」的压缩率/吞吐实测（纯 Go）
│   └── main.go
├── kafkainspect/       生产版工具：解码 Kafka 的 .index 稀疏索引（8 字节项）
│   └── main.go
├── rocketmqinspect/    生产版工具：解码 RocketMQ 的 CommitLog + ConsumeQueue（20 字节项）
│   └── main.go
├── run-kafka.sh        生产版 Kafka 五步实验（段滚动 / 稀疏索引 / 删索引重建 / 截断恢复）
├── run-rocketmq.sh     生产版 RocketMQ 实验（CommitLog 混写 / ConsumeQueue N×20）
├── raw-kafka.txt       Kafka 实验的原始输出留存（正文数字的出处）
├── raw-rocketmq.txt    RocketMQ 实验的原始输出留存（正文数字的出处）
└── go.mod
```

## 一、原理版：稀疏 vs 稠密索引

**不依赖任何中间件**，纯 Go 跑一段最小演示，看两种索引形状的取舍：

```bash
cd tools/examples/43.9-storage-index
go run ./principle
```

输出的是：稀疏索引（Kafka 式，每 4 KiB 一条 8 字节项）和稠密索引（RocketMQ 式，每条 20 字节项）在索引体积、单次查找耗时上的对比。**注意这是内存态数字**，只说明取舍方向，不等于磁盘延迟。

## 二、生产版：Kafka 的段与稀疏索引

**依赖**：Docker，`apache/kafka:3.7.0`（KRaft 单节点，无需 ZooKeeper）。

脚本会自己起一个带宿主目录挂载的 Kafka 容器（端口 19095），然后跑五步：

```bash
cd tools/examples/43.9-storage-index
./run-kafka.sh all
```

| 步骤 | 演示什么 | 关键结论 |
|---|---|---|
| `seg` | `segment.bytes=1024` 被拒 / 32 KiB 滚 4 个段 | 段名 = baseOffset；段太小写入被拒 |
| `idx` | 2.4 万条消息量稀疏索引 | 索引/日志 = 1/530，每项 8 字节 |
| `dump` | `kafka-dump-log.sh` 摊开索引 | 索引项落在批次边界，offset 单调 |
| `rebuild` | 删 `.index` 重启 | 索引从 `.log` 自动重建，终点 offset 不变 |
| `truncate` | 硬杀 + 截断 `.log` 重启 | 尾部按损坏截掉，offset 24000 → 22612 |

完整原始输出见 `raw-kafka.txt`。正文里所有 Kafka 数字都出自这份输出。

**注意**：脚本会 `docker rm -f` 掉名为 `luban439-kafka` 的容器并清空 `/tmp/43.9-kafka-data`，确认不冲突再跑。

## 三、生产版：RocketMQ 的 CommitLog + ConsumeQueue

**依赖**：Docker，`apache/rocketmq:5.3.1`（nameserver + broker）。

先起两个容器（如果之前没起）：

```bash
docker network create luban439-net 2>/dev/null
docker run -d --name luban439-ns --network luban439-net -p 19876:9876 apache/rocketmq:5.3.1 sh mqnamesrv
sleep 8

# 用 Docker named volume 挂 store（关键：见下方「磁盘满的坑」）
docker volume create rmqstore
docker run --rm -v rmqstore:/data alpine sh -c 'chown -R 3000:3000 /data && chmod 775 /data'

docker run -d --name luban439-broker --network luban439-net -p 20911:10911 -p 20909:10909 \
  -v rmqstore:/home/rocketmq/store \
  -e "NAMESRV_ADDR=luban439-ns:9876" \
  -e "JAVA_OPT_EXT=-Xms512m -Xmx1024m -Xmn256m -XX:MaxDirectMemorySize=512m" \
  apache/rocketmq:5.3.1 sh mqbroker
```

> **磁盘满的坑（真实失败路径）**：RocketMQ 写入前会检查 store 所在文件系统的使用率，默认超过 90% 就报 `CODE: 14 DESC: service not available ... disk is full` 拒绝写入。如果你用 `-v /tmp/xxx:/home/rocketmq/store` 这种 bind mount，容器内看到的是宿主机根分区的使用率（本机当时 94%），调 `diskMaxUsedSpaceRatio` 等参数都绕不过物理磁盘判断。解法是改用 **Docker named volume**（存在 Docker 自己的磁盘镜像里，使用率通常只有 10%），并把目录属主设成 rocketmq 用户（UID 3000），否则 broker 会因权限不足在启动时 NPE。

然后跑实验：

```bash
cd tools/examples/43.9-storage-index
./run-rocketmq.sh all
```

| 步骤 | 演示什么 | 关键结论 |
|---|---|---|
| `commit` | 两个主题交替发消息，解码 CommitLog | 全校混写：order-body 和 pay-body 严格交叉贴进同一文件 |
| `cq` | 解码 ConsumeQueue，按 N×20 跳 CommitLog | 第 N 条索引位置 = N×20，零扫描，两次绝对定位 |

完整原始输出见 `raw-rocketmq.txt`。

## 三、生产版辅助：压缩率实测

纯 Go，不依赖任何中间件：

```bash
cd tools/examples/43.9-storage-index
go run ./compress
```

10 万条订单 JSON 的 gzip 三档压缩率/吞吐，支撑正文「按批压缩、broker 不解压、选快不选狠」的结论。

## 复现口径

- 正文里的所有「本机实测」数字，都能用上面的命令重新跑出来；环境差异（CPU、磁盘）会让吞吐这类数字有波动，但**结论（稀疏省 50 倍空间、稠密快 4–8 倍、压缩率 9–12 倍）是稳定的**。
- Kafka 的 `raw-kafka.txt` 和 RocketMQ 的 `raw-rocketmq.txt` 是原始输出留存，正文数字的出处。
- 跑不通的（比如没有 Docker）就标「未验证 + 缺什么条件」，不要拿「预期输出」冒充。
