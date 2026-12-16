# 3.2 个人信息保护与 GDPR · 示例区

对应节：[3.2 个人信息保护与 GDPR](../../../v2/需求/3-行业合规与外部约束/3.2-个人信息保护与GDPR.md)。

两层演示：

- `principle/main.go`：纯标准库，字段台账驱动的分类校验 → 脱敏视图 → 删除副本并集。写死 4 个字段，`go run main.go` 直接跑，输出可手算核对。
- `production/main.go`：手写最小 RESP 客户端连真实 Redis 7-alpine，演示 `seed`（五副本写入明文）→ `export`（脱敏导出，无单独同意的 face 被省略）→ `erase`（按台账删）→ `audit`（残余扫描，退出码 2）。配 `datamap.json`（完整台账）与 `datamap-incomplete.json`（漏登记「日志」副本）两条路径。

## 跑法

原理版：

```bash
cd principle && go run main.go
```

生产版（先起 Redis，映射到 16379）：

```bash
docker run -d --rm --name pipl32-redis -p 16379:6379 redis:7-alpine
cd production && go run . -addr 127.0.0.1:16379 -action seed  -map datamap.json
go run . -addr 127.0.0.1:16379 -action export -map datamap.json
go run . -addr 127.0.0.1:16379 -action erase  -map datamap-incomplete.json   # 台账漏「日志」
go run . -addr 127.0.0.1:16379 -action audit  -map datamap.json              # 退出码 2：日志副本残留
go run . -addr 127.0.0.1:16379 -action seed  -map datamap.json >/dev/null     # 可退：重新写入
go run . -addr 127.0.0.1:16379 -action erase -map datamap.json                # 五副本全删
go run . -addr 127.0.0.1:16379 -action audit -map datamap.json               # 退出码 0：干净
docker rm -f pipl32-redis
```

## 真实输出

- `raw/local-native.txt`：本机 macOS / go1.27.1 原理版。
- `raw/remote-native-and-docker.txt`：远程 Ubuntu 24.04.1 / go1.24.5 原生 + 远程 Docker 29.10.2（`golang:1.24-alpine` 跑原理版、`alpine:3.20` 挂静态二进制跑生产版），含失败路径退出码 2、恢复后干净退出码 0。

三端原理版逐字一致；生产版的 seed/export/失败路径在原生与容器里结论一致（仅耗时不同）。

## 浮动说明

- Redis 键的返回顺序由 `SCAN` 决定，正文展示的是排序后的稳定结果。
- 手机号 / 身份证号 / 人脸值是示例常量，非真实个人信息。
- 台账 `copies` 字段决定删除范围——这正是「删干净」的工程抓手；漏登记一处，`audit` 就会报残余。
