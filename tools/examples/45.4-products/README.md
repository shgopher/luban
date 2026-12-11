# 45.4 示例：三个产品放在同一台机器上，同一条查询打三次

对应节：[45.4 产品 (Elasticsearch / Solr / OpenSearch)](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.4-产品对比.md)

两层演示，原理层不依赖任何服务，生产层连三个真实产品：

| 层 | 目录 | 回答什么 |
|---|---|---|
| 原理层 | `code/` | 不看任何产品，用 Go 把这条查询的 BM25 分数手算出来，当作对账指纹 |
| 生产层 | `cmp/` | 同一条查询分别打到 Elasticsearch 8.15.3 / OpenSearch 2.17.1 / Solr 9.7.0，比分数、比接口、比失败路径、比怎么退 |

两层的接缝在 `corpus.ndjson` 与查询词 `phone` 上：同一个语料文件、同一个查询词、同一套 BM25 参数。原理层先算出 `0.5625126 / 0.4838701 / 0.4245198 / 0.3781382`，生产层再从三个产品各取一遍分数对齐——**ES 与 OpenSearch 逐位相同，Solr 恒为同一个数乘 0.4545**。

## 跑法

```bash
# 原理层：Go，无外部依赖
cd code && go run .

# 生产层：起三个产品（ES 复用 .cache 里 8.15.3 的 tar 包；OpenSearch/Solr 走 Docker）
cd ..
./run.sh up        # ES 9520、OpenSearch 9521、Solr 9522（并建 Solr core fp）
./run.sh license   # 打印三个发行包自带的 LICENSE.txt 头几行
./run.sh demo      # 第 1、2、3、5、6 步：版本 → 分数对账 → ILM/ISM → kNN → 别名回退 → 迁移账
./run.sh fail      # 第 4 步的三条失败路径：字段爆炸、请求打到错的产品、kNN 少开关
./run.sh down      # 停掉容器与 ES 进程
./run.sh all       # up + license + demo + fail
```

`run.sh` 需要 `curl`、`go`、`docker`。Elasticsearch 走官方 tar 包（`artifacts.elastic.co`），如果机器上跑过 45.2 / 45.3 的示例，会直接复用 `.cache/es/elasticsearch-8.15.3`，不重复下载 430MB；OpenSearch 不提供 macOS 的 tar 包，所以走 Docker 镜像。

## 目录

| 文件 | 内容 |
|---|---|
| `corpus.ndjson` | 8 条商品标题，原理层与生产层共用这一个文件 |
| `code/main.go` | 原理层：分词 → tf/dl → N/n/avgdl → idf → 逐篇算分 → 指纹 |
| `cmp/main.go` | 生产层：三产品版本、同查询分数对账、生命周期间接、kNN、字段爆炸、别名回退、迁移账 |
| `run.sh` | 起停三个产品、建 Solr core、打印许可证、按模式调 `cmp` |

## 环境

- Elasticsearch **8.15.3**（Lucene 9.11.1），官方 tar 包，单节点，堆 512MB
- OpenSearch **2.17.1**（Lucene 9.11.1），官方 Docker 镜像，关掉 security 插件，堆 768MB
- Apache Solr **9.7.0**（Lucene 9.11.1），官方 Docker 镜像，单机模式 + core `fp`，字段 `title(text_general)`
- Go **1.21+**，macOS Apple Silicon

三个版本故意选在**同一个 Lucene 大版本**上，这样「分数是否逐位相同」才是一个干净的问题。版本一旦跨到 Lucene 10，结论要重测——正文「版本已经在分道」那节解释了为什么。

## 真实输出（原理层）

```
$ cd code && go run .

语料：8 篇（../corpus.ndjson），查询词 "phone"
N=8（有该字段的文档数） n=5（含该词的文档数） avgdl=2.8750（平均字段长度）
idf = ln(1 + (8-5+0.5)/(5+0.5)) = 0.4924765

文档   长度     词频   BM25 分数      标题
2      2        1      0.5625126      phone case
1      3        1      0.4838701      phone screen protector
8      3        1      0.4838701      phone repair kit
5      4        1      0.4245198      phone holder for car
3      5        1      0.3781382      phone screen protector tempered glass

指纹（前 12 位十六进制）= b9bba8790606
```

## 真实输出（生产层）

```
$ ./run.sh demo

== 0. 三款产品各自的版本与 Lucene 内核 ==
产品               自身版本       Lucene    
Elasticsearch    8.15.3     9.11.1    
OpenSearch       2.17.1     9.11.1    
Solr             9.7.0      9.11.1    

== 1. 同一批 8 条文档、同一个 mapping、同一段 match 查询 ==
字段类型：ES/OpenSearch 的 title=text（standard 分词）；Solr 的 title=text_general

文档     ES 8.15.3      OpenSearch 2.17.1  Solr 9.7.0    
1        0.4838701        0.4838701            0.2199410     
2        0.5625126        0.5625126            0.2556875     
3        0.3781382        0.3781382            0.1718810     
5        0.4245198        0.4245198            0.1929635     
8        0.4838701        0.4838701            0.2199410     
命中       5                5                    5             

== 2. 同一个运维动作「索引生命周期」，三款产品的接口不是同一个 ==
ES      GET /_ilm/status               → 200 {"operation_mode":"RUNNING"}
OS      GET /_ilm/status               → 400 {"error":"no handler found for uri [/_ilm/status] and method [GET]"}
OS      GET /_plugins/_ism/policies    → 200 {"policies":[],"total_policies":0}
Solr    GET /_ilm/status               → 404 <html> <head> <meta http-equiv="Content-Type" content="text/html;charset=ISO-8859-1"/> <title>Error 404 Not Fo…

== 3. 向量检索：同一个需求，字段类型与前置开关都不一样 ==
ES      dense_vector（index:true, similarity:l2_norm） → 200
ES      knn 查询（参数名 query_vector） → 命中 2 条，max_score=0.9975452
OS      knn_vector 但没开 index.knn → 400 Failed to parse mapping [_doc]: Cannot set modelId or method parameters when index.knn setting i…
OS      knn_vector + index.knn:true → 200
OS      直接发 ES 那段请求（参数名 query_vector）→ 400 [1:26] Failed to parse list:  expecting START_ARRAY but got VALUE_STRING
OS      换成自己的写法（参数名 vector）→ 命中 2 条，max_score=0.9950249
Solr    DenseVectorField 又是另一套（查询用 {!knn f=v1 [...]}），本示例未实测

== 5. 可退：换产品/换索引都靠别名做一次原子切换 ==
ES  _reindex created=8；别名 shop 命中数 切前 5 / 切后 5
OS  _reindex created=8；别名 shop 命中数 切前 5 / 切后 5

== 6. 对账：三款产品的分数能不能互相搬 ==
ES 与 OpenSearch 的最大逐位差：0.000000000（同一内核、同一 Lucene 版本，应当为 0）
Solr ÷ ES 的比值范围：[0.454545, 0.454545]（恒为常数 → 排序一致、绝对值不可比）
结论：换产品时，离线评估的「排序指标」可以搬，写死的「分数阈值」不可以搬。
```

## 真实输出（失败路径）

```
$ ./run.sh fail

== 0. 三款产品各自的版本与 Lucene 内核 ==
产品               自身版本       Lucene    
Elasticsearch    8.15.3     9.11.1    
OpenSearch       2.17.1     9.11.1    
Solr             9.7.0      9.11.1    

== 4-1. 失败路径：自动 mapping + 动态字段名 → 两产品同一个 1000 上限 ==
ES  第 26 篇（字段累计 1000）→ 400 [1:14] failed to parse: Limit of total fields [1000] has been exceeded while adding new fields [1]
OS  第 26 篇（字段累计 1000）→ 400 Limit of total fields [1000] has been exceeded

== 4-2. 失败路径：把 ES 的请求原样打到 Solr ==
POST /fp/_search（ES 的查询接口）                           → 404 <html> <head> <meta http-equiv="Content-Type" content="text/html;charset=ISO-8859-1"/> <ti…
GET  /fp/_cluster/health（ES 的健康接口）                   → 404 <html> <head> <meta http-equiv="Content-Type" content="text/html;charset=ISO-8859-1"/> <ti…
GET  /solr/fp/select?q=title:phone（Solr 自己的）         → 200 {   "responseHeader":{     "status":0,     "QTime":40,     "params":{       "q":"title:pho…

== 4-3. 失败路径：从 OpenSearch 顺手抄 ES 的 kNN 写法 ==
OS 上写 ES 的 dense_vector → 400 Failed to parse mapping [_doc]: No handler for type [dense_vector] declared on field [emb]
```

## 真实输出（许可证）

```
$ ./run.sh license

== Elasticsearch 8.15.3 发行包里的 LICENSE.txt（前 4 行）==
Elastic License 2.0

URL: https://www.elastic.co/licensing/elastic-license
== Elasticsearch LICENSE.txt 里与「托管服务」直接相关的那一段 ==
## Limitations

You may not provide the software to third parties as a hosted or managed
service, where the service provides users with access to any substantial set of
the features or functionality of the software.

== OpenSearch 2.17.1 容器里的 LICENSE.txt（前 4 行）==
                                 Apache License
                           Version 2.0, January 2004
                        http://www.apache.org/licenses/

== Solr 9.7.0 容器里的 LICENSE.txt（前 4 行）==
                                 Apache License
                           Version 2.0, January 2004
                        http://www.apache.org/licenses/
```

## 哪些数字会漂

- **不会漂**：三个 `GET /` 的版本号与 `lucene_version`；同一批文档的分数（同一 Lucene 版本下逐位相同）；`Solr ÷ ES = 0.4545` 这个比值；`_[ilm|plugins]` 的 200/400/404；字段爆炸的 1000 阈值与报错文本；原理层全部输出。
- **会漂**：`max_score` 之外的 `took`；`_reindex` 的耗时（本例只有 8 条，看不出差别）；Solr 的 `QTime`。
- **换版本会漂**：跨 Lucene 大版本（ES 9.x / OpenSearch 3.x / Solr 10.x）后，分词器默认值、向量量化、`_score` 封装都可能改过，分数比值不再是 1 或 0.4545。**迁移前用自己语料重跑一次对账，不要沿用示例里的数字。**

## 明确未验证的

1. **Solr 的向量检索**：`DenseVectorField` + `{!knn}` 语法只写进对比表，没有实测；SolrCloud 的分片与副本也没有跑（需要先起 ZooKeeper 集群）。
2. **SolrCloud 的故障演练**：只验证了「单机 Solr 没有 collection API」（400 `Solr instance is not running in SolrCloud mode.`）与 `solr start --help` 里的 `-z/--zk-host`，没有真的起一个 3 节点 ZK 再挂掉一台看表现。
3. **托管产品**：AWS OpenSearch Service、Elastic Cloud、云厂商的 Elasticsearch 托管版，其默认值（分片数、`refresh_interval`、是否强制副本）与自建不同，未验证。
4. **Lucene 10 一线**：ES 9.x / OpenSearch 3.x / Solr 10.x 都没跑，正文只引用官方发布说明与版本号，没有实测分数。
5. **规模**：全部实验最大 8 条文档 + 一个 1000 字段的爆炸索引，没有在真实规模（千万级）上验证过迁移耗时与 P99。
6. **许可证的法律效力**：`LICENSE.txt` 的文本是实测读出来的，但「这么用算不算违反」要法务判断，示例只证明「文件里写了什么」。
