# 53.5 契约测试 · 可复现实证

对应章节：[53.5 契约测试](../../../../v2/L5-工程效能/53-测试与质量保障/53.5-契约测试.md)。

## 跑法

远程环境：Ubuntu 24.04.1 / Docker 29.10.2 / Go 1.24.5。

```bash
# 1 起 Broker（Postgres + Pact Broker，端口 9292）
docker network create luban5353-net
docker run -d --name luban5353-pg --network luban5353-net \
  -e POSTGRES_USER=pactbroker -e POSTGRES_PASSWORD=pactbroker -e POSTGRES_DB=pactbroker \
  postgres:16-alpine
docker run -d --name luban5353-broker --network luban5353-net -p 9292:9292 \
  -e PACT_BROKER_DATABASE_URL=postgres://pactbroker:pactbroker@luban5353-pg:5432/pactbroker \
  pactfoundation/pact-broker:3.2.0-pactbroker2.124.0

# 2 把本目录拷到 /root/luban5353，执行
sh run-remote-lean.sh > raw/04-remote-final.log 2>&1
```

无需联网拉依赖：两个 Go 程序只用标准库；镜像钉死版本如上。

## 目录

- `principle/`：原理版。消费者期望写在 `contract.json`，`contract_test.go` 用 `httptest` 起真实 handler 回放并按子集比对；`PROVIDER_BODY` 环境变量切换生产者实现，用来演示字段改名如何当场变红。
- `pacts/web-order-api-v1.json`、`v2.json`：两版消费者契约，v1 依赖 `total`，v2 依赖 `total_cents`。
- `verify/main.go`：生产者验证器。从 Broker 拉真实 pact、回放、把成功/失败结果发布回 Broker（与 pact-go 的行为同构）。
- `run-remote-lean.sh`：完整流程脚本（发布契约 → 四次验证 → 记录部署 → can-i-deploy → 回滚 → 失败路径）。
- `raw/04-remote-final.log`：远程真实回显，正文引用的输出都出自这里。

## 真实输出摘要

- 原理版：默认响应多返回 `trace_id`，两个测试 PASS；把 `total` 改名为 `total_cents`，`TestProviderHonorsContract` 报 `.total: 缺少字段`，退出码 1。
- 生产者验证：`p1 vs v1` PASS、`p1 vs v2` FAIL、`p2 vs v2` PASS、`p2 vs v1` FAIL，四次结果都成功写入 Broker（HTTP 201）。
- 门禁：生产里只有 web v1 时 `order-api p1` 可部署（rc 0）；web v2 上线后 `p1` 变 rc 1、`p2` 为 rc 0；消费者回滚到 v1 后 `p2` 又变 rc 1。
- 可退：`can-i-deploy --dry-run` 打印矩阵但不返回失败退出码；`record-deployment web v1` 会自动把 v2 标记为下线。
- 失败路径：Broker 不可达时 CLI 打印 `Failed to access pact broker path ''`，退出码 1。

## 会漂的数字

- `verificationDate`、环境 UUID、容器 ID 每次运行都不同，正文不作为判据。
- `can-i-deploy` 表格里的 consumer/provider 版本名与 rc 是判据，脚本固定写死。
- 原理版日志里的 `(0.00s)` / `(0.02s)` 是耗时，不引用为结论。
