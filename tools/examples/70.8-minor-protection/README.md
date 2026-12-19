# 70.8 未成年人保护与内容分级 — 可运行示例

文章：[`v2/L4-组件与技术/70-内容与社交/70.8-未成年人保护与内容分级.md`](../../../v2/L4-组件与技术/70-内容与社交/70.8-未成年人保护与内容分级.md)

## 目录结构

```
70.8-minor-protection/
├── code/
│   ├── go.mod
│   ├── cmd/principle/main.go   # 纯标准库：年龄分档、分级过滤、时长、消费、私信、家长绑定
│   └── cmd/prod/main.go        # MySQL 8.4.3 + Redis 8.10.2：并发时长、消费、私信、绑定码、配置回滚
└── raw/
    ├── principle.txt
    └── prod.txt
```

## 运行

```bash
# 原理版（无依赖）
go run ./cmd/principle

# 生产版：MySQL 端口 13397（库 ch70_9）、Redis 端口 16397
docker run -d --name luban70-mysql --network host -e MYSQL_ROOT_PASSWORD=root mysql:8.4.3 --port=13397
docker run -d --name luban70-redis --network host redis:8.10.2 --port=16397 --save ''
docker exec luban70-mysql mysql -h127.0.0.1 -P13397 -uroot -proot -e "CREATE DATABASE IF NOT EXISTS ch70_9"
MYSQL_ADDR=127.0.0.1:13397 REDIS_ADDR=127.0.0.1:16397 go run ./cmd/prod
```

## 实测要点

- 年龄分档：11 岁儿童 `maxRating=7` 可见 2 条，16 岁青少年 `maxRating=12` 可见 3 条，26 岁成人 `maxRating=18` 可见 6 条（含默认评级 18 的未分级新帖 id=99）。
- 时长并发：额度 5 分钟，20 个并发先 GET 后 INCRBY 的写法放行 20 次、已用 20 分钟；Redis Lua 原子写法放行 5 次、拒绝 15 次、已用 5 分钟。
- 跨天：用量 key 带日期 `youth:usage:301:20261220`，明日 key 用量自动为 0；TTL 到当天午夜自动过期（数值随运行时刻变化）。
- 消费并发：月限额 80 元，10 个并发各 30 元，naive 成功 10 次共 300 元；事务 + `FOR UPDATE` 成功 2 次共 60 元，拒绝 8 次，剩余 20 元。
- 私信：naive 信任客户端 `adult_claim=true` 放行；safe 读库里年龄与 `youth_mode`，儿童与青少年模式返回 403，成人放行。
- 家长绑定：5 个并发使用同一绑定码只成功 1 次，重复使用返回 false。
- 可退：把 `youth_daily_minutes` 从 5 改成 2 后 3 次请求只放行 2 次；从 `policy_history` 回滚到 5 后 5 次请求全部放行。