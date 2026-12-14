# 16.4 因果一致性 · 示例区

对应节：[16.4 因果一致性](../../../v2/L1-分布式原理/16-一致性模型/16.4-因果一致性.md)。

## 原理版（principle/）

纯 Go，无外部依赖，模拟三个副本用向量时钟判断依赖是否已满足。

```bash
cd principle
go run main.go        # 输出见 raw.txt
go vet main.go
```

输出（本机 go1.27.1/darwin arm64 与远程 go1.24.5/linux amd64 逐字一致，见 `raw.txt`）：

```
输入 a1=[1 0 0] b1=[1 1 0]（依赖 a1） c1=[0 0 1]（并发）；到达顺序 c1,b1,a1
R2-无依赖检查       朴素投递=[c1 b1 a1]
R2-依赖检查        依赖投递=[c1 a1 b1] 缓冲次数=1 轮数=2 时钟=[1 1 1]
```

读法：无依赖检查时 `b1` 跑到它依赖的 `a1` 前面，就是因果气泡；带依赖检查时 `b1` 被缓冲 1 次，等 `a1` 到达后按 `c1,a1,b1` 投递，因果保住。

## 生产版（production/）

真实 MongoDB 8.0.40 副本集上的因果会话。MongoDB 的因果会话用 `operationTime`（因果令牌）保证：同一会话内读到自己刚写的数据，先读后写时因果顺序不断。

```bash
# 本机：起一个单成员副本集（有 oplog，operationTime 才有效）
docker run -d --name luban164-rs0 -p 17018:27017 mongo:8.0 --replSet rs0 --bind_ip_all
docker exec luban164-rs0 mongosh --quiet --eval 'rs.initiate({_id:"rs0",members:[{_id:0,host:"127.0.0.1:27017"}]})'
docker cp run.js luban164-rs0:/tmp/run.js
docker exec luban164-rs0 mongosh --quiet "mongodb://127.0.0.1:27017/?directConnection=true" /tmp/run.js
```

输出见 `raw-prod.txt`（本机）与 `raw-prod-remote.txt`（远程 189.24.91.75，MongoDB 8.0.40）：

```
A 因果会话写后读: {"_id":"P","title":"帖子P","v":1} operationTime=1797232909/1
B 写跟随读: {"_id":"C","type":"comment","replyTo":"P","title":"评论C","v":1} operationTime=1797232909/2
C 令牌推进: 1797232909/1 -> 1797232909/2
D2 重复_id err=MongoServerError: E11000 duplicate key error collection: luban164.posts index: _id_ dup key: { _id: "P" }
D1 结束会话再用 err=MongoExpiredSessionError: Use of expired sessions is not permitted
ROLLBACK 删除测试数据 2 条
```

浮动说明：`operationTime` 是秒级时间戳 + 递增序号，每次运行都不同；两端行为与结论一致，只有这两个数会漂。

## 收尾

测试数据在脚本末尾由 `ROLLBACK` 段自行删除。示例未创建镜像、卷或永久文件；只新建了容器 `luban164-rs0`，未删除任何既有资源。
