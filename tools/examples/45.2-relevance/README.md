# 45.2 示例：TF-IDF vs BM25 打分、参数扫描、NDCG 评估、真实 ES 里的排序与调参

对应节：[45.2 相关性排序：TF-IDF、BM25、字段权重与离线评估](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.2-相关性排序.md)

两层演示，原理层不依赖任何服务，生产层连真实 Elasticsearch：

| 层 | 目录 | 回答什么 |
|---|---|---|
| 原理层 | `code/` | TF-IDF 与 BM25 的每一项怎么算、排名为什么不同、k1/b 各自控制什么、NDCG 怎么算 |
| 生产层 | `es/` | 真实 ES 8.15.3 里 BM25 参数怎么钉、字段权重与业务权重怎么加、三条真实失败路径、怎么换参数并可退 |

两层**同源**：`code/corpus.json` 里的 `title_terms` / `body_terms` 是本机 ES 的 analysis-smartcn 对同一段文本的真实切分结果（由 `gen/` 一次性导出）。所以原理层算出的 BM25 分，能和 ES 自己返回的 `_score` 逐位对账（doc2：原理层 `0.69882979`，ES `0.69882980`）。

## 跑法

```bash
# 原理层：Go，无外部依赖
cd code && go run .

# 生产层：起 ES（首次会下载 425MB tar 包并装 analysis-smartcn），再跑 Go 客户端
cd ..            # 回到本目录
./run.sh up      # 起 ES 到 http://127.0.0.1:9220，已运行则复用
./run.sh demo    # go run code/main.go + go run es/main.go
./run.sh down    # 停掉脚本起的 ES

# 想重新导出切分结果（改了语料才需要）
cd gen && ES_URL=http://127.0.0.1:9220 go run .
```

`run.sh` 需要 `curl`、`go`、`tar`。ES 用官方 tar 包（`artifacts.elastic.co`），不依赖 Docker Hub。

## 目录

| 文件 | 内容 |
|---|---|
| `code/main.go` | 统计量 → doc2 逐项拆解 → TF-IDF/BM25 两套得分与排名 → NDCG@5 → k1 饱和表 → b 扫描 → 字段权重 → 业务权重 |
| `code/corpus.json` | 13 条文档：原文、真实切分结果、销量、上架日期、人工相关性标注（0–3） |
| `es/main.go` | 八步：环境 → 建索引钉死 k1/b → 灌数据 → 默认打分 + `_explain` → 字段权重 → 业务权重与三条失败路径 → 时间衰减 → reindex + 别名换参数 |
| `gen/main.go` | 一次性工具：把语料喂给 ES 的 smartcn，导出真实切分写回 `corpus.json` |
| `run.sh` | 起/停 ES、装插件、跑两层演示；关掉磁盘水位线（本机磁盘常年高水位，否则分片不分配、索引一直 red） |

## 环境

- Elasticsearch **8.15.3**（Lucene 9.11.1），官方 tar 包 `elasticsearch-8.15.3-darwin-aarch64.tar.gz`
- 插件 `analysis-smartcn` 8.15.3（官方中文词典分词，随 `run.sh up` 安装）
- Go **1.27.1**，macOS Apple Silicon；ES 与客户端同机，单节点、`number_of_replicas: 0`
- 宿主机磁盘水位线已关闭（见 `run.sh` 注释）

## 真实输出（原理层）

```
$ cd code && go run .

== 0. 语料（title 字段的切分来自真实 smartcn）==
doc0  [4] [手机 屏幕 更换 教程]
doc1  [11] [手机 维修 屏幕 维修 电池 维修 主 板 维修 摄像头 维修]
doc2  [3] [手机 屏幕 保护膜]
doc3  [1] [手机]
doc4  [5] [笔记本 电脑 屏幕 维修 指南]
doc5  [6] [手机 屏幕 总成 原装 拆 机件]
doc6  [7] [手 机壳 手机 膜 手机 支架 套装]
doc7  [5] [换 屏幕 要 多少 钱]
doc8  [4] [屏幕 清洁剂 手机 适用]
doc9  [5] [手机 屏幕 碎 了 怎么办]
doc10 [6] [曲面 屏 手机 贴 膜 教程]
doc11 [3] [手机 维修 报价单]
doc12 [5] [手机 屏幕 上 门 维修]

== 1. 查询词「手机 屏幕」的统计量 ==
文档总数 N = 13，title 平均长度 avgdl = 5.00
term 手机   df = 11  idf = 0.196710
term 屏幕   df = 9  idf = 0.387766

== 2. BM25 逐项拆解 doc2（与 ES _explain 对账）==
term 手机   freq=1 idf=0.196710 tf=0.5434783 boost=2.2 → 0.23519709
term 屏幕   freq=1 idf=0.387766 tf=0.5434783 boost=2.2 → 0.46363270
doc2 BM25 合计 = 0.69882979

== 3. 每个文档的两套得分 ==
doc   词数     TF-IDF    BM25      标注   标题
doc0  4      0.5348    0.6366    3    手机屏幕更换教程
doc1  11     0.5348    0.3920    0    手机维修 屏幕维修 电池维修 主板维修 摄像头维修
doc2  3      0.5348    0.6988    2    手机屏幕保护膜
doc3  1      0.1671    0.2924    0    手机
doc4  5      0.3677    0.3878    0    笔记本电脑屏幕维修指南
doc5  6      0.5348    0.5403    3    手机屏幕总成 原装拆机件
doc6  7      0.3341    0.2431    0    手机壳 手机膜 手机支架 套装
doc7  5      0.3677    0.3878    2    换屏幕要多少钱
doc8  4      0.5348    0.6366    1    屏幕清洁剂 手机适用
doc9  5      0.5348    0.5845    3    手机屏幕碎了怎么办
doc10 6      0.1671    0.1818    1    曲面屏手机贴膜教程
doc11 3      0.1671    0.2352    1    手机维修报价单
doc12 5      0.5348    0.5845    3    手机屏幕上门维修

TF-IDF 排名：doc0(0.535) doc1(0.535) doc2(0.535) doc5(0.535) doc8(0.535) doc9(0.535) doc12(0.535) doc4(0.368) doc7(0.368) doc6(0.334) doc3(0.167) doc10(0.167) doc11(0.167) 
BM25   排名：doc2(0.699) doc0(0.637) doc8(0.637) doc9(0.584) doc12(0.584) doc5(0.540) doc1(0.392) doc4(0.388) doc7(0.388) doc3(0.292) doc6(0.243) doc11(0.235) doc10(0.182) 

== 4. 离线评估 NDCG@5（标注见 corpus.json 的 relevance）==
TF-IDF  NDCG@5 = 0.6714
BM25    NDCG@5 = 0.8093

== 5. k1 控制“出现多少次就不再加分”（dl=avgdl）==
tf     k1=0.6    k1=1.2    k1=2.0
1      0.6250    0.4545    0.3333   
2      0.7692    0.6250    0.5000   
3      0.8333    0.7143    0.6000   
5      0.8929    0.8065    0.7143   
10     0.9434    0.8929    0.8333   
20     0.9709    0.9434    0.9091   
50     0.9881    0.9766    0.9615   

== 6. b 控制“长文档扣多少”（doc1，标题 11 个 term）==
b      doc1 BM25
0.00   0.5845
0.30   0.4885
0.75   0.3920
1.00   0.3533

== 7. 字段权重 title^3（只是把 title 的分乘 3，不改排序逻辑）==
title^3 排名：doc2(2.096) doc0(1.910) doc8(1.910) doc9(1.753) doc12(1.753) doc5(1.621) doc1(1.176) doc4(1.163) doc7(1.163) doc3(0.877) doc6(0.729) doc11(0.706) doc10(0.545) 
注意：单一字段上乘常数不改变名次——boost 要跨字段才有用（见生产版 multi_match）。

== 8. 业务权重（销量）把相关性淹没 ==
BM25×log1p(销量) 排名：doc2(6.422) doc8(3.861) doc9(3.252) doc5(3.151) doc0(3.053) doc6(1.860) doc7(1.741) doc4(1.594) doc1(1.087) doc10(0.912) doc11(0.808) doc3(0.524) doc12(0.000) 
NDCG@5 = 0.7783（纯 BM25 是 0.8093）
```

## 真实输出（生产层）

```
$ cd es && ES_URL=http://127.0.0.1:9220 go run .

== 1. 环境 ==
Elasticsearch 8.15.3（Lucene 9.11.1，default），集群状态：green
插件：analysis-smartcn

== 2. 建索引 shop_rank：similarity 显式写死 k1/b ==
similarity my_bm25 = map[b:0.75 k1:1.2 type:BM25]

== 3. 灌入 13 条文档（与原理层同源）==
_count = 13

== 4. 默认 BM25 打分（title 字段）==
match title=手机 屏幕： 命中 13 条
   _id=2   _score=0.69883    手机屏幕保护膜
   _id=0   _score=0.63656    手机屏幕更换教程
   _id=8   _score=0.63656    屏幕清洁剂 手机适用
   _id=9   _score=0.58448    手机屏幕碎了怎么办
   _id=12  _score=0.58448    手机屏幕上门维修
   _id=5   _score=0.54027    手机屏幕总成 原装拆机件
   _id=1   _score=0.39203    手机维修 屏幕维修 电池维修 主板维修 摄像头维修
   _id=4   _score=0.38777    笔记本电脑屏幕维修指南
   _id=7   _score=0.38777    换屏幕要多少钱
   _id=3   _score=0.29241    手机
   _id=6   _score=0.24313    手机壳 手机膜 手机支架 套装
   _id=11  _score=0.23520    手机维修报价单
   _id=10  _score=0.18183    曲面屏手机贴膜教程

_explain doc2（逐项拆开，和原理层第 2 步对账）==
matched=true 总分=0.69882980
  weight(title:手机 in 2) [PerFieldSimilarity], result of: 0.23519710
      score(freq=1.0), computed as boost * idf * tf from: 0.23519710
          boost                                  2.20000000
          idf, computed as log(1 + (N - n + 0.5) / (n + 0.5)) from: 0.19671029
              n, number of documents containing term 11.00000000
              N, total number of documents with field 13.00000000
          tf, computed as freq / (freq + k1 * (1 - b + b * dl / avgdl)) from: 0.54347825
              freq, occurrences of term within document 1.00000000
              k1, term saturation parameter      1.20000000
              b, length normalization parameter  0.75000000
              dl, length of field                3.00000000
              avgdl, average length of field     5.00000000
  weight(title:屏幕 in 2) [PerFieldSimilarity], result of: 0.46363273
      score(freq=1.0), computed as boost * idf * tf from: 0.46363273
          boost                                  2.20000000
          idf, computed as log(1 + (N - n + 0.5) / (n + 0.5)) from: 0.38776553
              n, number of documents containing term 9.00000000
              N, total number of documents with field 13.00000000
          tf, computed as freq / (freq + k1 * (1 - b + b * dl / avgdl)) from: 0.54347825
              freq, occurrences of term within document 1.00000000
              k1, term saturation parameter      1.20000000
              b, length normalization parameter  0.75000000
              dl, length of field                3.00000000
              avgdl, average length of field     5.00000000

== 5. 字段权重：title^3 > body ==
multi_match title^3 + body： 命中 13 条
   _id=2   _score=2.09649    手机屏幕保护膜
   _id=0   _score=1.90967    手机屏幕更换教程
   _id=8   _score=1.90967    屏幕清洁剂 手机适用
   _id=9   _score=1.75343    手机屏幕碎了怎么办
   _id=12  _score=1.75343    手机屏幕上门维修
   _id=5   _score=1.62082    手机屏幕总成 原装拆机件
   _id=3   _score=1.22494    手机
   _id=1   _score=1.17608    手机维修 屏幕维修 电池维修 主板维修 摄像头维修
   _id=7   _score=1.16461    换屏幕要多少钱
   _id=4   _score=1.16330    笔记本电脑屏幕维修指南
   _id=6   _score=0.72938    手机壳 手机膜 手机支架 套装
   _id=11  _score=0.70559    手机维修报价单
   _id=10  _score=0.54550    曲面屏手机贴膜教程

== 6. 业务权重：BM25 × log1p(销量) ==
function_score log1p(sales)： 命中 13 条
   _id=2   _score=2.78922    手机屏幕保护膜
   _id=8   _score=1.67700    屏幕清洁剂 手机适用
   _id=9   _score=1.41247    手机屏幕碎了怎么办
   _id=5   _score=1.36838    手机屏幕总成 原装拆机件
   _id=0   _score=1.32581    手机屏幕更换教程
   _id=6   _score=0.80777    手机壳 手机膜 手机支架 套装
   _id=7   _score=0.75591    换屏幕要多少钱
   _id=4   _score=0.69229    笔记本电脑屏幕维修指南
   _id=1   _score=0.47205    手机维修 屏幕维修 电池维修 主板维修 摄像头维修
   _id=10  _score=0.39621    曲面屏手机贴膜教程
   _id=11  _score=0.35076    手机维修报价单
   _id=3   _score=0.22754    手机
   _id=12  _score=0.00000    手机屏幕上门维修

失败路径 1：把销量为 0 的文档用 log 修饰器 → -Infinity
HTTP 400
  field value function must not produce negative scores, but got: [-Infinity] for field value: [0.0]; consider using log1p or log2p instead of log to avoid negative scores
对照：同一个查询把 modifier 换成 log1p 就正常（上面第 6 步已经跑过）。

失败路径 2：script_score 返回负分
HTTP 400
  script_score script returned an invalid score [-0.21423891] for doc [0]. Must be a non-negative score!

失败路径 3：想在线改 k1（已开着的索引）
HTTP 400
  Can't update non dynamic settings [[index.similarity.my_bm25.k1]] for open indices [[shop_rank/KBSs0-mVTI-c41_MjjvmVQ]] unless the `reopen` query parameter is set to true. Alternatively, close the indices, apply the settings changes, and reopen the indices

== 7. 时间衰减：gauss(publish_date) ==
function_score gauss 时间衰减： 命中 13 条
   _id=2   _score=0.69643    手机屏幕保护膜
   _id=0   _score=0.61223    手机屏幕更换教程
   _id=8   _score=0.58834    屏幕清洁剂 手机适用
   _id=12  _score=0.58439    手机屏幕上门维修
   _id=9   _score=0.58101    手机屏幕碎了怎么办
   _id=5   _score=0.47326    手机屏幕总成 原装拆机件
   _id=1   _score=0.38846    手机维修 屏幕维修 电池维修 主板维修 摄像头维修
   _id=4   _score=0.25086    笔记本电脑屏幕维修指南
   _id=6   _score=0.24289    手机壳 手机膜 手机支架 套装
   _id=7   _score=0.20187    换屏幕要多少钱
   _id=10  _score=0.06057    曲面屏手机贴膜教程
   _id=11  _score=0.02398    手机维修报价单
   _id=3   _score=0.00001    手机

== 8. 换参数：shop_rank_v2（k1=2.0, b=0.3）+ _reindex + 别名原子切换 ==
_reindex：13/13 条
别名 shop → shop_rank_v2（应用只认别名）

k1=1.2 b=0.75（旧索引）全 13 条：
   _id=2   0.69883 手机屏幕保护膜
   _id=0   0.63656 手机屏幕更换教程
   _id=8   0.63656 屏幕清洁剂 手机适用
   _id=9   0.58448 手机屏幕碎了怎么办
   _id=12  0.58448 手机屏幕上门维修
   _id=5   0.54027 手机屏幕总成 原装拆机件
   _id=1   0.39203 手机维修 屏幕维修 电池维修 主板维修 摄像头维修
   _id=4   0.38777 笔记本电脑屏幕维修指南
   _id=7   0.38777 换屏幕要多少钱
   _id=3   0.29241 手机
   _id=6   0.24313 手机壳 手机膜 手机支架 套装
   _id=11  0.23520 手机维修报价单
   _id=10  0.18183 曲面屏手机贴膜教程
k1=2.0 b=0.3（新索引，走别名）全 13 条：
   _id=2   0.63530 手机屏幕保护膜
   _id=0   0.60883 手机屏幕更换教程
   _id=8   0.60883 屏幕清洁剂 手机适用
   _id=9   0.58448 手机屏幕碎了怎么办
   _id=12  0.58448 手机屏幕上门维修
   _id=5   0.56200 手机屏幕总成 原装拆机件
   _id=1   0.47135 手机维修 屏幕维修 电池维修 主板维修 摄像头维修
   _id=4   0.38777 笔记本电脑屏幕维修指南
   _id=7   0.38777 换屏幕要多少钱
   _id=6   0.27836 手机壳 手机膜 手机支架 套装
   _id=3   0.23418 手机
   _id=11  0.21382 手机维修报价单
   _id=10  0.18914 曲面屏手机贴膜教程

可退：把 _aliases 反过来再发一次，秒回旧参数；参数对比用 _settings 确认。
```

## 哪些数字会漂

- **不会漂**：所有 `_score`（除第 7 步时间衰减外）、`_explain` 逐项、`idf` / `tf` / `avgdl`、NDCG@5、k1/b 扫描表——只要语料和 ES 8.15.3 的 BM25 实现不变，重跑逐位一致（已复跑三次）。
- **会漂（按天）**：**第 7 步时间衰减那一整组分数**。`gauss` 用的是 `origin: "now"`，而语料里的 `publish_date` 是固定日期，所以每过一天衰减系数都会变一点，末位小数会漂（已实测隔天复跑：`0.69644 → 0.69643`）。**名次基本不变**——它本来就是用来演示“老内容掉下去”的，不是用来对账的。
- **会漂（每次运行）**：`took`（毫秒耗时）、索引 UUID、`_reindex` 的 `took`、失败路径 3 报错里的索引 UUID。
- **换 ES 大版本会漂**：Lucene 的 BM25 实现或 `field_norm` 编码若变，`_score` 会变。所以正文里钉了版本号。
- **换分词器会漂**：切分结果一变，`df` / `avgdl` / 全部得分都变。`corpus.json` 里存了切分结果，就是为了让它不漂。

## 明确未验证的

1. **IK 插件**：本示例用官方 `analysis-smartcn`（随发行版分发、安装不依赖 GitHub）。IK 的 `ik_max_word` / `ik_smart` 在本机未安装验证，切换方式相同（改 mapping 里的 `analyzer`）。
2. **Docker 路径**：`run.sh` 走官方 tar 包。Docker 方式等价能力未在本机跑通（沙箱下 Docker 凭据链问题）。
3. **分布式行为**：本示例单节点、`number_of_replicas: 0`。**跨分片打分不一致**（同一文档在不同分片上 `idf`/`avgdl` 不同、协调节点用 `dfs_query_then_fetch` 才一致）在本示例里没有复现，属于 [45.3 搜索引擎架构](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.3-搜索引擎架构.md) 的范围。
4. **大数据量**：`avgdl` / `df` 在百万级文档上的分布、以及 `dfs_query_then_fetch` 的额外开销，都没有实测。
