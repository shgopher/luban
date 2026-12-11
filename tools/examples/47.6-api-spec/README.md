# 47.6 API 设计规范 · 实验包

对应正文：[47.6 API 设计规范（REST / OpenAPI / 版本策略）](../../../v2/L4-组件与技术/47-网关与入口/47.6-API设计规范.md)

一条命令复跑正文里的全部判定与数字：

```bash
./verify.sh                     # 打印到终端
./verify.sh > REPORT-prod.txt   # 正文引用的就是这份输出
```

依赖：Go 1.24+、[oasdiff](https://github.com/oasdiff/oasdiff) 1.43.0（`go install github.com/oasdiff/oasdiff@v1.43.0`）、bash。不用 Docker，不联网。

## 目录

| 路径 | 是什么 |
|---|---|
| `specs/order-v1.0.yaml` | 基线：`amount` 是 `integer/int64`，`remark` 是可选字段，`status` 有三个取值 |
| `specs/order-v1.1.yaml` | 只做兼容变更：新增可选字段 `channel`、可选查询参数 `include`、新端点 `/orders/{id}/items` |
| `specs/order-v1.2-deprecate.yaml` | 兼容变更 + 弃用：`remark` 端点与字段打 `deprecated: true` 与 `x-sunset: 2027-06-30` |
| `specs/order-v1.2-too-soon.yaml` | 反面样本：同样弃用，但 `x-sunset` 只剩 25 天 |
| `specs/order-v1.2-nosunset.yaml` | 反面样本：只标 `deprecated: true`，不给 `x-sunset` |
| `specs/order-v2.0.yaml` | 破坏性：`amount` 改 `string`、`remark` 删除、`created_at` 新增必填、`status` 少一个枚举值、`remark` 端点删除；`info.version: 2.0.0` |
| `specs/order-v2.1-undeclared.yaml` | 反面样本：内容同 v2.0，但 `info.version` 还写 `1.1.0`（「小改，不用升版本」） |
| `principle/main.go` | 原理版：40 行判定器，只比字段清单，不解析 OpenAPI |
| `replay/main.go` | 运行时对拍：同一份「旧客户端」，分别打 `/v1` 与 `/v2`，让 oasdiff 报的三处变更真的坏一次 |
| `ci-gate.sh` | 可抄的闸门脚本：三道闸（破坏性变更 / 豁免过期 / 剩余 error） |
| `ci.yml` | 同一套闸门接进 GitHub Actions 的写法 |
| `ignore-err-v2.txt` | v2.0.0 的破坏性变更白名单（逐条写理由 + 到期日） |
| `ignore-err.txt` | 单条豁免的最小样本（用来讲格式陷阱） |
| `REPORT-prod.txt` | 本次正文引用的真实输出（`verify.sh` 生成） |

## 规格

- Go `1.27.1` / darwin-arm64
- oasdiff `1.43.0`
- 闸门参数：`--fail-on ERR`、`--deprecation-days-stable 180`、`--err-ignore`
- 弃用期下限 180 天；`x-sunset` 取 `2027-06-30`

## 会漂的数字

- `sunset date ... is too small` 里的天数差随**运行日期**变化：`2027-01-05` 在 2026-12-11 只差 25 天，换一天跑差值就变，但「小于 180」的结论不变。
- 闸门 2 的「过期 / 有效」判定读的是当天日期；把 `到期` 改成过去日期即可复现 BLOCK。
- oasdiff 的判定文案属于该版本输出，升级版本后 `--err-ignore` 里的文案要同步核对（本包已把这条写进正文「豁免清单」一节）。
