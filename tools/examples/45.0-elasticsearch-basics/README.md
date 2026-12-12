# 45.0 Elasticsearch 上手：示例区

对应正文：[45.0 Elasticsearch 上手：索引、文档与查询 DSL](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.0-Elasticsearch上手.md)。

## 实测环境

- Ubuntu 24.04.1 LTS，x86_64，1 核 1.9 GB 内存，远程 Linux 服务器。
- Elasticsearch 8.15.3（镜像 `docker.elastic.co/elasticsearch/elasticsearch:8.15.3`，`build_hash=f97532e680b555c3a05e73a74c28afb666923018`）。
- 插件 `analysis-smartcn`；`discovery.type=single-node`，`xpack.security.enabled=false`，堆固定 512 MB，HTTP 只绑 `127.0.0.1:9200`。
- 远程机器上有外部脚本会定期 `docker kill` 所有容器，所以查询段的真实回显来自**同版本、同插件**的 systemd host 进程；装起过程的 Docker 命令与它等价，`setup.sh` / `run.sh` 是标准 Docker 复现路径，`setup-host.sh` / `run-host.sh` 是在这台共享机器上绕开清理脚本的复现路径。

## 原理版（不依赖 Elasticsearch）

```bash
cd principle
go run . | tee principle-raw.txt
```

`main.go` 用同一份 6 条文档，把 `match` / `term` / `range` / `bool` 四层 DSL 翻译成集合运算并打印每一步。`principle-raw.txt` 是真实输出：match 5 条、match+and 4 条、term 整串 0 条、term 单词 4 条、term category 3 条、range 2 条、bool 4 条，和生产版逐一对得上。

## 生产版：一条命令起环境并跑完

Docker 路径（普通机器推荐）：

```bash
bash setup.sh
bash run.sh > raw.txt 2>&1
bash teardown.sh
```

共享服务器路径（外部脚本会清理容器时使用）：

```bash
bash setup-host.sh
bash run-host.sh > raw.txt 2>&1
bash teardown.sh
```

`raw.txt` 里每一段都是 `$ 命令` + 原始回显，没有「预期输出」；公网 IP 已替换为文档保留地址 `203.0.113.10`，主机名已替换为 `es450-demo`，其余逐字保留。关键数字：

| 段 | 命令要点 | 真实回显 |
|---|---|---|
| 分词 | `_analyze` standard / smartcn | `手/机/屏/幕` 对 `手机/屏幕` |
| 建索引 | `PUT shop_products` | `acknowledged: true` |
| 写入 | `_bulk?refresh=wait_for` | `errors: false`，6 条 `created` |
| 查询 | `match` / `match+and` / `term` / `range` / `bool` | 5 / 4 / 0 / 4 / 3 / 2 / 4 条 |
| 失败 1 | 连 `9201` | `curl: (7) Failed to connect ...` |
| 失败 2 | `operator: xor` | `No enum constant org.elasticsearch.index.query.Operator.XOR`，400 |
| 失败 3 | `price: "很贵"` | `document_parsing_exception` + `number_format_exception`，400 |
| 失败 4 | `from=10001&size=10` | `Result window is too large ... [10000] but was [10011]`，400 |
| 退 | `DELETE shop_products` | `acknowledged: true`，`_cat/indices` 回到空 |

## 文件清单

- `setup.sh`：Docker 起容器 + 装插件 + 重启等待。
- `setup-host.sh`：从镜像拷出发行包 + systemd 起 host 进程（共享服务器实测路径）。
- `run.sh` / `run-host.sh`：逐条打印命令与回显，写 `raw.txt`。
- `teardown.sh`：停服务、删容器和数据卷、确认 9200 释放。
- `mapping.json`：`title` 用 `zh` 分词，`category` 用 `keyword`，`price` 用 `float`。
- `products.ndjson`：6 条 `_bulk` 文档，和原理版同源。
- `analyze-standard.json` / `analyze-smartcn.json`：分词对账请求体。
- `q-*.json`：7 条查询 DSL 请求体。
- `fail-*.json`：两条失败路径请求体。
- `raw.txt`：生产版全部真实回显。
- `teardown-raw.txt`：`teardown.sh` 的收尾回显（`9200 已释放`）。
- `principle/`：Go 原理版源码与真实输出。

## 浮动说明

`took`、`_score`、节点名、集群 UUID、`_cat/nodes` 的 cpu/load 会随机器状态变；命中条数、报错类型、`acknowledged` 与字段结构固定。重跑前确认 9200 没被别的进程占用。
