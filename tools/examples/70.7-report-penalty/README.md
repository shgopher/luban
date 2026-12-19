# 70.7 举报处理、账户处罚与信用治理 — 可运行示例

文章：[`v2/L4-组件与技术/70-内容与社交/70.7-举报处理、账户处罚与信用治理.md`](../../../v2/L4-组件与技术/70-内容与社交/70.7-举报处理、账户处罚与信用治理.md)

## 目录结构

```
70.7-report-penalty/
├── code/
│   ├── go.mod
│   ├── cmd/principle/main.go   # 纯标准库：去重聚合 → 处罚 → 申诉回滚 → 信用水位
│   └── cmd/prod/main.go        # MySQL 8.4.3：建表、并发验收、申诉幂等、dry-run 降级
└── raw/
    ├── principle.txt
    └── prod.txt
```

## 运行

```bash
# 原理版（无依赖）
go run ./cmd/principle

# 生产版：先准备 MySQL（端口 13397），库名 ch70_8
docker run -d --name luban70-mysql --network host \
  -e MYSQL_ROOT_PASSWORD=root mysql:8.4.3
docker exec luban70-mysql mysql -h127.0.0.1 -P13397 -uroot -proot -e "CREATE DATABASE IF NOT EXISTS ch70_8"
MYSQL_ADDR=127.0.0.1:13397 go run ./cmd/prod
```

## 实测要点

- 同一举报人重复提交 100 次 + 另两人各 1 次 → `report` 只有 3 行，`reporters=3`，优先级从 1 升到 2（紧急）。
- 20 个并发的「先查后插」审核请求，没有唯一键时写入 20 条重复处罚；加上 `UNIQUE(ticket_id,user_id)` 后只成功 1 次。
- 申诉通过并发 10 次只回滚 1 次：处罚 `status=3`，反向台账 `revoke:1` 只 1 行，信用分回到 100。
- 再犯封禁 -30 后信用分 70 → 水位「限流」；把 `end_at` 改到过去后，下一次写请求惰性过期放行。
- `feature_flag.penalty_enforce=0` 时进入 dry-run：返回允许并记录「本该被禁言拦截」，开关恢复后重新拦截。