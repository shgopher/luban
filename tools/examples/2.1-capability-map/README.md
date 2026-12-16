# 2.1 业务能力地图 · 示例区

对应章节：[2.1 业务能力地图](../../../v2/需求/2-业务与领域建模/2.1-业务能力地图.md)。

两层演示：原理版把能力清单按边界聚合、找出无人认领的能力；生产版是一份可直接进 CI 的能力地图门禁，读真实 CSV，给出可判定的退出码。

## 跑法

```bash
# 原理版：固定 9 个能力、6 个边界，输出确定
cd principle && go run . && cd ..

# 生产版：编译后跑二进制（go run 会把子程序 exit code 包成 1，失败路径必须跑二进制）
cd production
go build -o /tmp/luban21-gate .
/tmp/luban21-gate -file capabilities.csv            # 补齐后的清单 → GATE_EXIT=0
/tmp/luban21-gate -file bad-unmapped.csv             # 2 个能力无主 → GATE_EXIT=2
/tmp/luban21-gate -file bad-overload.csv             # 订单中心承载 6/9=66% → GATE_EXIT=3
/tmp/luban21-gate -file bad-unmapped.csv -dry-run    # 可退：只告警不卡口 → GATE_EXIT=0
/tmp/luban21-gate -file nope.csv                     # 读失败 → GATE_EXIT=4
```

前置：本机装 Go（示例用 Go 1.21 语法，实测本机 go1.27.1、远程 Ubuntu 24.04.1 go1.24.5 均通过）。生产版不需要任何外部服务，只读 CSV 文件，纯标准库。

## 真实输出（远程 Ubuntu 24.04.1 / go1.24.5 原生 + alpine:3.20 容器，逐字一致）

原理版：

```
能力总数=9  声明边界数=6  已映射=7  未映射=2
未映射能力: [会员画像 客服工单]
  订单中心=2
  库存中心=1
  风控中心=1
  履约中心=2
  财务中心=1
  营销中心=0
空转边界(0能力): [营销中心]
最大承载: 订单中心 2/7=28.57% (上限 40%)
超载边界(>40%): []
VERDICT=ALARM 未映射能力需补边界或明确不做
```

生产版五条路径（退出码来自编译后的二进制，非 `go run`）：

| 输入 | 关键回显 | GATE_EXIT |
|---|---|---|
| `capabilities.csv` | `CAPS=9 MAPPED=9 UNMAPPED=0` / `REASON=PASS` | 0 |
| `bad-unmapped.csv` | `MAPPED=7 UNMAPPED=2` / `UNMAPPED_LIST=[会员画像 客服工单]` / `REASON=HAS_UNMAPPED` | 2 |
| `bad-overload.csv` | `订单中心=6` / `OVERLOAD_LIST=[订单中心] LIMIT=40%` / `REASON=HAS_OVERLOAD` | 3 |
| `bad-unmapped.csv -dry-run` | `DRY_RUN=1 WOULD_EXIT=2 REASON=HAS_UNMAPPED ACTUAL_EXIT=0` | 0 |
| `nope.csv` | `READ_ERROR=1 ... no such file or directory` | 4 |

完整三端回显在 `raw/local-principle.txt`、`raw/remote-native.txt`、`raw/remote-docker.txt`。

## 假设与浮动说明

- 能力清单是示例数据，9 个能力、6 个边界固定写死，输出确定，不含随机数或时间戳，三端逐字一致。
- `capabilities.csv` 的 `SHA256_12` 是文件前 12 位摘要，改一个字节就变；正文只用它证明「检查的就是这份文件」，不是安全签名。
- 承载上限 40% 是团队约定值，不是行业标准；改 `-loadLimitPct` 需重新编译，正文说明这是可调策略。
- `dry-run` 是过渡手段：门禁刚上线时先告警不卡口，等清单补齐后再去掉该参数转为硬门禁。
- 远程验证只建 `/root/luban21-20261216/` 与临时二进制/容器（`--rm`），未删远程任何既有内容。
