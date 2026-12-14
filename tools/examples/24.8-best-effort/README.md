# 24.8 最大努力通知：示例区

对应节：[24.8 最大努力通知](../../../v2/L1-分布式原理/24-分布式事务/24.8-最大努力通知.md)。

两层演示，同一组机制、各自独立可跑：

- **原理版** `principle/`：纯 Go + map/切片，不连任何组件，回答「它怎么动」。四个场景把退避重试、幂等去重、查询兜底的状态变化摊开。
- **生产版** `production/`：真 HTTP 回调服务（`net/http`）+ HMAC-SHA256 签名 + 幂等落盘 `data/ledger.json` + 退避重试 + 查询接口 + 对账补推，回答「它怎么上线」。

## 跑法

前置：Go 1.21+（本机实测 1.27.1，远程实测 1.24.5）。

```bash
# 原理版
cd principle && go run . && cd ..

# 生产版：先编译成二进制（避免 go run 把退出码包成 1）
cd production && go build -o /tmp/be248 .
/tmp/be248 full       # 一次送达 + 幂等去重 + 查询兜底 + 对账补推
/tmp/be248 retry      # 前两次 500、第三次 200 的真退避重试
/tmp/be248 badsign    # 签名错误 → HTTP 401，退出码 5
/tmp/be248 dryrun     # 可退开关：只打印不真发，退出码 0
cd ..
```

生产版每次运行会把 `data/ledger.json` 当作账本起点；示例为可复现，跑前用 `echo '{}' > data/ledger.json` 清空自己的账本文件。程序只写这个自建账本，不碰任何外部对象。

## 真实回显

全部在 `raw/`，文件名即环境：

| 文件 | 内容 |
|---|---|
| `local-principle.txt` / `remote-principle.txt` | 原理版四场景，本机 1.27.1 与远程 1.24.5 输出逐字一致 |
| `local-prod-full.txt` / `remote-prod-full.txt` | 生产版：送达/幂等/查询兜底/对账补推 + 最终账本两笔各入账一次 |
| `local-prod-retry.txt` / `remote-prod-retry.txt` | 生产版：前两次 500 第三次 200，账本入账一次 |
| `local-prod-badsign.txt` / `remote-prod-badsign.txt` | 失败路径：错误签名 HTTP 401、退出码 5 |
| `local-prod-dryrun.txt` / `remote-prod-dryrun.txt` | 可退开关：不真发、账本未变、退出码 0 |

两端四模式 + 原理版全部 `diff` 逐字一致（`MATCH`）。

## 浮动说明

- 生产版用 `httptest.NewServer` 起在随机端口，回显里统一脱敏为 `<peer>`，所以两端可逐字比对。
- `data/ledger.json` 是示例自建账本，每次清空后重跑，结果稳定；不清空则重复键不会再入账（这正是幂等的预期行为）。
- HMAC 签名（`X-Sign`）用固定密钥 `demo-shared-secret-248` 算出，故回显里的签名串稳定可复现；生产环境密钥应从密钥管理服务读取，不得写死在代码里。
- 退避序列 `[1s, 5s, 30s]` 在示例里只打印、不真的 sleep，便于一次跑完；生产实现按真实退避等待并加随机抖动。
