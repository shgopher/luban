# 70.1 创作与发布管理 示例区

对应书稿：[70.1 内容生产与审核](../../../v2/L4-组件与技术/70-内容与社交/70.1-内容生产与审核.md) 的 `## 创作与发布管理` 一节。

本目录给两层演示：**原理版**（纯 Go 标准库，内存版草稿/版本/定时/删除/AI 标识）和**生产版**（MySQL 8.4.3 + Go 1.27.1，`author_content`、`content_version`、`publish_event` 三张表）。

## 目录

```
70.1-authoring/
├── code/
│   ├── go.mod
│   ├── cmd/principle/main.go   # 原理版
│   └── cmd/prod/main.go        # 生产版（MySQL 库 ch70_1）
└── raw/
    ├── principle.txt
    └── prod.txt
```

## 怎么跑

```bash
# 容器已启动时（本机 luban70-mysql 在 13397，库 ch70_1 已建）
docker exec luban70-go sh -c 'cd /luban/tools/examples/70.1-authoring/code && go run ./cmd/principle'
docker exec -e MYSQL_ADDR=127.0.0.1:13397 luban70-go sh -c 'cd /luban/tools/examples/70.1-authoring/code && go run ./cmd/prod'

# 从零起 MySQL（示例）
docker run -d --name luban701a-mysql --network host -e MYSQL_ROOT_PASSWORD=root mysql:8.4.3 --port=13397
docker exec luban701a-mysql mysql -h127.0.0.1 -P13397 -uroot -proot -e "CREATE DATABASE IF NOT EXISTS ch70_1 DEFAULT CHARSET utf8mb4"
```

## 实测要点（2026-12-19，raw/ 为原始输出）

- 原理版：创建 AI 草稿 id=1 label="AI生成内容"；10 并发编辑 expectedVersion=1 成功 1 冲突 9、当前 v2、版本数 2；清除 AI 标识被拒；已发布内容编辑后 editing_review/private 公开不可见作者可见，复核通过恢复 published/public；定时未到期 0 条、到期 10 并发成功 1；删除第一次 1 第二次 0。
- 生产版：MySQL 8.4.3；10 并发编辑成功 1 冲突 9、content_version 2 行；已发布编辑后 status=4/visibility=private 公开可见 false、作者 true，复核 affected=1 后公开 true；定时到期 10 并发成功 1、publish_event(publish_scheduled)=1；软删除第一次 affected=1 第二次 0；3 条内容里 1 条带 AI 标识。
