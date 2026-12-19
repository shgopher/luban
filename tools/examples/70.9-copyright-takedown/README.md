# 70.9 版权与侵权处置 — 可运行示例

文章：[`v2/L4-组件与技术/70-内容与社交/70.9-版权与侵权处置.md`](../../../v2/L4-组件与技术/70-内容与社交/70.9-版权与侵权处置.md)

## 目录结构

```
70.9-copyright-takedown/
├── code/
│   ├── go.mod
│   ├── cmd/principle/main.go   # 纯标准库：正文归一指纹、通知—反通知、到期下架、按人水印
│   └── cmd/prod/main.go        # MySQL 8.4.3：版权登记撞库、投诉通知、并发反通知、到期下架、水印溯源
└── raw/
    ├── principle.txt
    └── prod.txt
```

## 运行

```bash
# 原理版（无依赖）
go run ./cmd/principle

# 生产版：MySQL 8.4.3，端口 13397，库名 ch70_10
docker run -d --name luban70-mysql --network host -e MYSQL_ROOT_PASSWORD=root mysql:8.4.3 --port=13397
docker exec luban70-mysql mysql -h127.0.0.1 -P13397 -uroot -proot -e "CREATE DATABASE IF NOT EXISTS ch70_10"
MYSQL_ADDR=127.0.0.1:13397 go run ./cmd/prod
```

## 实测要点

- 正文归一指纹 `121cd285f7ed`：alice 的原创教程与 bob 改标题、加标点的转载内容命中同一指纹；按标题算指纹 `2469095e3314` 命中 false，绕不过正文归一。重复登记被 `UNIQUE(fingerprint)` 拒绝（Duplicate entry）。
- 投诉 #1 受理后先通知、给 48 小时反通知窗口，截止前扫描下架 0 条、content2 仍在线；10 个并发「通过反通知」只成功 1 次，restore 日志 1 条，content2 保持在线。
- 投诉 #2 无反馈：把截止时间改到 1 分钟前再扫描，到期下架 1 条，content4 状态变 2，takedown 日志 1 条。
- 水印：共享 `wm:content:1` 命中 2 个用户无法定位；一人一码 `3c23fadf161d` 溯源到 user=402 content=1。
- 可退：反通知通过把 content2 恢复为在线（state=1），disposition_log 只追加，记录 notice / restore / notice / takedown 四条。