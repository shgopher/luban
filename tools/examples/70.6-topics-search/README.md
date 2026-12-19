# 70.6-topics-search：话题、标签与内容搜索

[70.6 话题、标签与内容搜索 (话题页 / 热搜 / 内容检索)](../../../v2/L4-组件与技术/70-内容与社交/70.6-话题、标签与内容搜索.md) 的配套代码（Go 1.27.1 + MySQL 8.4.3 + Redis 8.10.2）。

## 目录

```text
70.6-topics-search/
├── code/
│   ├── go.mod
│   ├── cmd/principle/main.go   # 原理版：bigram 倒排 + 标签别名归一 + 审核态过滤 + 打分
│   ├── cmd/ngram/main.go       # 生产版 A：MySQL 8.4.3 ngram FULLTEXT + 标签归一 + 三条失败路径 + 可退
│   └── cmd/hotsearch/main.go   # 生产版 B：Redis 8.10.2 ZSet 热搜 + Lua 去重 + 冻结 + 快照退路
└── raw/
    ├── principle.txt           # 原理版真实输出（Go 1.27.1）
    ├── ngram.txt               # MySQL 8.4.3 @ 127.0.0.1:13397 真实输出
    └── hotsearch.txt           # Redis 8.10.2 @ 127.0.0.1:16397 真实输出
```

## 怎么跑

```bash
# 1. 起 MySQL 8.4.3 与 Redis 8.10.2（host 网络）
docker run -d --name luban70-mysql --network host -e MYSQL_ROOT_PASSWORD=root mysql:8.4.3 \
  --port=13397 --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci --ngram_token_size=2
docker run -d --name luban70-redis --network host redis:8.10.2 --port 16397 --save ''
docker exec luban70-mysql mysql -h127.0.0.1 -P13397 -uroot -proot -e \
  "CREATE DATABASE IF NOT EXISTS ch70_7 DEFAULT CHARSET utf8mb4"

# 2. 跑示例（任意有 Go 1.27.1 的环境；容器里把仓库挂进去同样可以）
cd tools/examples/70.6-topics-search/code
go mod tidy
go run ./cmd/principle     # 不需要 MySQL / Redis
MYSQL_ADDR=127.0.0.1:13397 REDIS_ADDR=127.0.0.1:16397 go run ./cmd/ngram
REDIS_ADDR=127.0.0.1:16397 go run ./cmd/hotsearch
```

## 关键结果（2026-12-19 实测）

- 原理版：归一前「#双11避坑#」「双十一避坑」各 1 条 → 归一后「双11避坑」2 条；搜索「避坑 定金」doc=2 得 5 分、doc=1 得 3 分，待审/下架被过滤。
- ngram 生产版：`ngram_token_size=2` 下 `MATCH ... AGAINST ('避坑 定金' IN BOOLEAN MODE)` 返回 doc=2（0.3261）、doc=1（0.1677）；忘写 state 过滤会泄露 state=2/3 两条；下架不同步索引仍能搜到 doc=2；单字「避」命中 0 条，接口按字数拦 400。
- 热搜：不按人去重同用户 500 次=500 分；Lua 去重后同用户 500 次只计 1 次；Top3 为 41 / 20 / 5；冻结后新用户搜索返回 0、分数不变；`search:hot:enabled=0` 退回 300 / 180 / 42 的快照。