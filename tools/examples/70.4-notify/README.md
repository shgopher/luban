# 70.4 互动事件的通知与聚合 示例区

对应书稿：[70.4 互动计数](../../../v2/L4-组件与技术/70-内容与社交/70.4-互动计数.md) 的 `## 互动事件的通知与聚合` 一节。

本目录给两层演示：**原理版**（纯 Go 标准库：event_id 去重、10 分钟窗口聚合、按人去重演员数、静默时段、并发送达只一次、未读数）和**生产版**（MySQL 8.4.3 + Go 1.27.1，六张表：notification_event_dedup、notification_aggregate、notification_aggregate_actor、notification_inbox、unread_counter、notification_delivery_log；库 ch70_4）。

## 目录

```
70.4-notify/
├── code/
│   ├── go.mod
│   ├── cmd/principle/main.go
│   └── cmd/prod/main.go
└── raw/
    ├── principle.txt
    └── prod.txt
```

## 怎么跑

```bash
docker exec luban70-go sh -c 'cd /luban/tools/examples/70.4-notify/code && go run ./cmd/principle'
docker exec -e MYSQL_ADDR=127.0.0.1:13397 luban70-go sh -c 'cd /luban/tools/examples/70.4-notify/code && go run ./cmd/prod'
```

## 实测要点（2026-12-19，raw/ 为原始输出）

- 原理版：9 条原始事件 + 1 条重放 → 接受 9、去重 1、聚合 3；点赞聚合 events=5 actors=3 title=「u1 等 3 人赞了你的帖子」，评论聚合一 actors=1 title=「u4 评论了你的帖子（3 条）」，关注；窗口结束前送达 0、到点 10 并发送达 3、推送 3、收件箱 3、未读 3；标记已读第一次 affected=1 第二次 0 未读 2；静默事件 23:30 deliverAt 次日 08:00，23:41 送达 0、次日 08:00 送达 1、未读 3、推送总次数 4。
- 生产版：MySQL 8.4.3 ch70_4；9+1 去重接受 9 去重 1；点赞 events=5 演员数=3 title「u1 等 3 人赞了你的帖子」、评论 events=3 演员数=1 title「u4 评论了你的帖子（3 条）」、关注；u1 actor 行 event_cnt=3；窗口结束前送达 0、到点 10 并发扫描送达 3、已送达=3 收件箱=3 日志=3 未读=3；已读第一次 1 第二次 0 未读 2；静默事件 deliver_at=2026-12-20 08:00，23:41 送达 0、次日 08:00 送达 1 未读 3 日志总数 4；去重表事件 10 接受 9 聚合 4 推送 4。
