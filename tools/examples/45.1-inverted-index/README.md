# 45.1 示例：倒排索引 / 三种分词 / 短语查询 / ES 里的分词不一致与修复

对应节：[45.1 倒排索引与分词](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.1-倒排索引与分词.md)

两层演示，一层不依赖任何服务，另一层连真实 Elasticsearch：

| 层 | 目录 | 回答什么 |
|---|---|---|
| 原理层 | `code/` | 倒排表长什么样、三种切法在词表/命中上的差别、位置信息为什么能做短语查询、docID 差值编码省多少 |
| 生产层 | `es/` | 真实 ES 8.15.3 里 `_analyze` 怎么切、索引/查询分词不一致怎么复现与排查、`_reindex` + 别名怎么修 |

## 跑法

```bash
# 原理层：Go，无外部依赖
cd code && go run .

# 生产层：起 ES（首次会下载 430MB tar 包并装 analysis-smartcn），再跑 Go 客户端
cd ..            # 回到本目录
./run.sh up      # 起 ES 到 http://127.0.0.1:9220，已运行则复用
./run.sh demo    # go run es/main.go + go run code/main.go
./run.sh down    # 停掉脚本起的 ES
```

`run.sh` 需要 `curl`、`go`、`tar`。ES 用官方 tar 包（`artifacts.elastic.co`），不依赖 Docker Hub；想用 Docker 也可以，见文末。

## 目录

| 文件 | 内容 |
|---|---|
| `code/main.go` | 三种切法 + 倒排结构 + AND（取交集）+ 短语查询（位置链）+ docID 差值/varint 字节数 |
| `es/main.go` | 八步：环境 → `_analyze` 对比 → 坏索引 shop_v1 → 0 命中两侧切分 → shop_v2 + `_reindex` + 别名切换 → `_termvectors` → match vs match_phrase → 关 positions 的真实报错 |
| `run.sh` | 起/停 ES、装插件、跑两层演示；关掉磁盘水位线（本机磁盘常年 90%+，否则分片不分配、索引一直 red） |

## 环境

- Elasticsearch **8.15.3**（Lucene 9.11.1），官方 tar 包 `elasticsearch-8.15.3-darwin-aarch64.tar.gz`
- 插件 `analysis-smartcn` 8.15.3（官方中文词典分词，随 `run.sh up` 安装）
- Go **1.27.1**，macOS Apple Silicon；ES 与客户端同机，单节点、`number_of_replicas: 0`
- 宿主机磁盘水位线已关闭（见 `run.sh` 注释），否则 ES 会因磁盘使用率 >90% 拒绝分配分片

## 真实输出（原理层）

```
$ cd code && go run .
== 语料 ==
doc0 手机维修换屏幕
doc1 手机屏幕保护膜
doc2 笔记本电脑维修
doc3 屏幕清洁剂手机适用
doc4 手机电池更换

== 三种切法的切分结果（doc0 = 手机维修换屏幕）==
单字     [手 机 维 修 换 屏 幕]
二元     [手机 机维 维修 修换 换屏 屏幕]
词典     [手机 维修 换 屏幕]

== 词表大小与倒排项 ==
切法     词表(term)   倒排项        总term数
单字     22         36         36
二元     25         31         31
词典     11         17         17

== 词表（词典）内容 ==
单字     [保 修 剂 屏 幕 手 护 换 更 本 机 池 洁 清 用 电 笔 维 脑 膜 记 适]
二元     [保护 修换 剂手 屏幕 幕保 幕清 手机 护膜 换屏 更换 本电 机屏 机电 机维 机适 池更 洁剂 清洁 电池 电脑 笔记 维修 脑维 记本 适用]
词典     [保护膜 屏幕 手机 换 更换 清洁剂 电池 电脑 笔记本 维修 适用]

== AND 查询 "手机 屏幕" ==
单字     命中 3 条：[0]手机维修换屏幕 [1]手机屏幕保护膜 [3]屏幕清洁剂手机适用
二元     命中 1 条：[1]手机屏幕保护膜
词典     命中 3 条：[0]手机维修换屏幕 [1]手机屏幕保护膜 [3]屏幕清洁剂手机适用

== 位置信息：doc0 的倒排列表 ==
手机   → doc0 tf=1 positions=[0]
维修   → doc0 tf=1 positions=[1]
屏幕   → doc0 tf=1 positions=[3]

== 短语查询 "手机 屏幕"（要求相邻且顺序一致）==
单字     命中 1 条：[1]手机屏幕保护膜
二元     命中 1 条：[1]手机屏幕保护膜
词典     命中 1 条：[1]手机屏幕保护膜

== docID 差值 + varint：整个词表的倒排项压缩 ==
单字     docID 原样 36 个整数 = 144 字节；前几个差值 [1 0 2 3 0 1 2 0]；varint 后 36 字节
二元     docID 原样 31 个整数 = 124 字节；前几个差值 [1 0 3 0 1 2 1 3]；varint 后 31 字节
词典     docID 原样 17 个整数 = 68 字节；前几个差值 [1 0 1 2 0 1 2 1]；varint 后 17 字节
```

## 真实输出（生产层）

```
$ ES_URL=http://127.0.0.1:9220 go run .

== 1. 环境 ==
Elasticsearch 8.15.3（Lucene 9.11.1，default/tar）
集群状态：green
插件：analysis-smartcn 8.15.3

== 2. 同一句话，三种分析器 ==
standard   [手 机 维 修 换 屏 幕]
smartcn    [手机 维修 换 屏幕]
whitespace [手机维修换屏幕]

== 3. 建坏索引 shop_v1：索引侧 standard、查询侧 whitespace ==
title: analyzer=standard, search_analyzer=whitespace，文档数 5

== 4. 数据在、词不在：查“手机屏幕” ==
查 "手机屏幕" → 0 条 []
查 "手机"   → 0 条 []
查 "手 机"  → 4 条 [屏幕清洁剂手机适用 手机屏幕保护膜 手机电池更换 手机维修换屏幕]
索引侧切分（field=title）     [手 机 屏 幕]
查询侧切分（search_analyzer） [手机屏幕]

== 5. 修：新索引 shop_v2 + _reindex + 别名原子切换 ==
_reindex：5/5 条
别名 shop → shop_v2
通过别名再查“手机屏幕”→ 4 条 [屏幕清洁剂手机适用 手机屏幕保护膜 手机电池更换 手机维修换屏幕]

== 6. 一条倒排列表里存了什么（doc2 的词条）==
保护膜  tf=1 positions=[2]
屏幕   tf=1 positions=[1]
手机   tf=1 positions=[0]

== 7. 词都出现 ≠ 相邻：match vs match_phrase ==
match        → 4 条 [屏幕清洁剂手机适用 手机屏幕保护膜 手机电池更换 手机维修换屏幕]
match_phrase → 1 条 [手机屏幕保护膜]

== 8. 关掉 positions 的字段做短语查询 ==
HTTP 400：failed to create query: field:[title] was indexed without position data; cannot run PhraseQuery
```

## 哪些数字会漂、哪些不会

- **不会漂**：三种分析器的切分结果、`_reindex` 的 5/5、命中条数、`match_phrase` 的报错文本、原理层的词表与命中列表——都由确定的输入决定。
- **会漂**：`_termvectors` 里词条的行序（按 term 字典序，实现改动可能变）、`took` 毫秒数（本示例没有打印）、`_cat` 输出里的节点名与磁盘数字。
- `store.size` 这类索引体积数字在 5 篇文档上没有意义，所以正文不引用；词表膨胀要看千级以上语料，示例只用原理层的 term 计数说话。

## 为什么生产层用 smartcn 而不是 IK

IK（`analysis-ik`）是中文生产环境最常见的选择，词典可自定义、支持细粒度/智能两种模式。本示例用官方 `analysis-smartcn` 的原因只有两条：

1. 它随官方发行版分发，`elasticsearch-plugin install` 直接装，不依赖 GitHub Releases 的可达性；
2. 它同样是**基于词典的中文分词**，演示“索引期词典分词 vs 查询期按字切”的差异，效果等价。

真实项目要自定义词典（品牌名、型号、网络新词）时，换 IK：

```bash
./bin/elasticsearch-plugin install https://github.com/infinilabs/analysis-ik/releases/download/v8.15.3/elasticsearch-analysis-ik-8.15.3.zip
# mapping 里把 smartcn 换成 ik_max_word（索引）/ ik_smart（查询）
```

这一步本机没有跑（GitHub Releases 下载未验证），命令来自 IK 官方安装说明，版本号与 ES 严格对齐。

## 用 Docker 跑（本机未验证）

```bash
docker run -d --name invlab-es -p 9220:9200 \
  -e discovery.type=single-node -e xpack.security.enabled=false \
  -e ES_JAVA_OPTS="-Xms1g -Xmx1g" \
  docker.elastic.co/elasticsearch/elasticsearch:8.15.3
# 插件必须重启前装好：进容器 bin/elasticsearch-plugin install --batch analysis-smartcn 后 docker restart invlab-es
```

本机 Docker 读取凭据链失败（`Keychain Error (-67674)`，沙箱环境），所以上面的命令**没有实测**；`run.sh` 走的是官方 tar 包路径，等价。
