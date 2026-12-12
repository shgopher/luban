# 44.18-vector-recall-filter：这一节所有命令的可跑环境

[44.18 向量数据库：IVF、HNSW、过滤与召回](../../../v2/L4-组件与技术/44-数据库/44.18-向量数据库.md) 的两层演示。

## 环境（2026-12-13 远程实测）

- 远程 Ubuntu 24.04.1 / Docker 29.10.2 / Go 1.24.5
- 镜像 `pgvector/pgvector:pg17`，扩展 `vector 1.0.0`
- 容器 `luban4418-pg`，端口只绑回环 `127.0.0.1:55418`，内存上限 640 MB、CPU 1 核
- 数据落命名卷 `luban4418data`；按项目约定**不删除任何远程对象**，实验结束只 `RESET` 会话参数
- 共享机器同时跑着别的实验容器，延迟波动很大；**召回数字可复现，延迟只作参考**

## 目录

| 文件 | 作用 |
|---|---|
| `principle/main.go` | 原理版：6 条 2 维向量、2 个簇，手算 IVF 的 nprobe 漏召回，零依赖 |
| `principle-raw.txt` | 原理版真实输出 |
| `production/01-schema.sql` | 建扩展、建普通表与按租户的 LIST 分区表 |
| `production/02-index.sql` | 灌数后建 IVFFlat 与各分区 HNSW |
| `production/main.go` | 灌 3 租户 × 4000 条 16 维向量；量 recall、前/后过滤与分区过滤 |
| `production/03-explain.sql` | 三种过滤的执行计划 |
| `production/04-fail.sql` | 五条真实失败路径 |
| `production/05-rollback.sql` | 参数回退（不删远程对象） |
| `production/run.sh` | 一键跑完（只创建，不删除） |
| `raw/` | 全部原始回显 |

## 实测数字（远程 1 核 / 1.9 GB 机器）

| 场景 | 结果 |
|---|---|
| 灌 3 租户 × 4000 条 = 12000 条 16 维 | 6.024 s |
| `ivfflat(lists=20)`，`probes=1/3/8`，20 条查询，K=10 | recall@10 = 0.440 / 0.865 / 1.000（两轮一致） |
| 同组 p50 延迟 | 首轮 10.89 / 2.55 / 18.24 ms；复跑 102.81 / 12.44 / 294.73 ms |
| 后过滤（全局 top-10 再筛租户 B） | 剩 0 条，recall@10=0.000，`Rows Removed by Filter: 10` |
| 前过滤（全局 IVF + `WHERE tenant='B'`） | 只返回 3 条，命中 1/10，`Rows Removed by Filter: 2754` |
| 按租户分区 + 本地 HNSW | 返回 10 条，recall@10=1.000，计划只出现 `docs4418_part_b_hnsw` |
| 五条失败路径 | 扩展未开、维度不符、opclass 错配、空表建 IVF、3072 维建 HNSW，全部有真实报错 |

查询向量是 `[0.976187,0.216930,0,…]`：更像租户 A，但查询发起方是租户 B，后过滤因此直接返回空。这是故意选的边界案例，用来暴露「全局 top-K 再过滤」的结构性缺陷。

## 跑法

```bash
# 原理版：本机即可
cd principle && go run .

# 生产版：在远程 Linux 上，先把 production/ 复制到 /root/luban4418/production/
cd /root/luban4418/production && ./run.sh
```

## 这里的数据从哪来

原理版是 6 条手算 2 维坐标；生产版是 3 个租户各 4000 条 16 维向量，每个租户有一个中心，文档 = 中心 + 固定种子的高斯噪声再归一化。这是**替身编码器**：它保证维度、簇结构和结果可复跑，但没有语义理解。生产里换成 embedding 模型输出，SQL 一字不改。
