# 58.1 ADR 体检器示例

对应章节：[58.1 ADR 实践](../../../v2/L5-工程效能/58-架构治理/58.1-ADR实践.md)

## 跑法

需要 Go 1.27.1（原验证环境）：

```bash
go run main.go
```

在远程 Ubuntu 24.04.1 LTS 的 Docker 容器 `golang:1.27.1-bookworm`（Go 1.27.1，linux/amd64）实测：

```console
$ go run main.go
ADR-001 消息队列选 Kafka accepted ok
ADR-002 缓存改用 Redis Cluster accepted FAIL 缺「后果」段
ADR-003 旧网关下线 superseded FAIL superseded 但替代编号无效
ADR-004 数据库分库分表 accepted ok
ADR-004 重复编号 proposed FAIL 编号重复（与「数据库分库分表」冲突）
ADR-005 支付网关换供应商 proposed WARN 缺「替代方案」段

汇总：6 篇，FAIL 3，WARN 1
结论：ADR 索引不可发布；先修 FAIL，再合并
exit status 1
```

退出码为 1，可接入 CI 阻止不合格的 ADR 合入。生产版 adr-tools v3.0.0 的命令与失败路径见正文“生产版”一节。