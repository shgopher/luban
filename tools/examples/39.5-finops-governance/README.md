# 39.5-finops-governance：账单归因与治理

对应节：[39.5 FinOps 与账单治理](../../../v2/L3-质量属性/39-成本/39.5-FinOps与账单治理.md)。

两件交付物都在：原理版回答「Δ成本怎么拆」，生产版回答「真实账单怎么读进程序、怎么归因」。

## 跑法

环境：macOS / Go 1.27.1（darwin arm64）。三个程序都只用标准库，无需 `go mod`。

```bash
cd tools/examples/39.5-finops-governance

# 原理版：两行账单，手算量/价/交叉项
GO111MODULE=off go run principle/main.go

# 原理版（完整）：两个月账单，三因子分解 + 覆盖率 + 预算（37.8% 那段）
GO111MODULE=off go run principle/two-month/main.go

# 生产版：从导出的账单 CSV 读明细，算总额 / 归因 / 覆盖率 / 预算
GO111MODULE=off go run production/main.go -bill production/bill.csv \
  -orders 545000 -growth 0.06 -planned 6000

# 可退：只校验 CSV，不产出报表、不写任何系统
GO111MODULE=off go run production/main.go -bill production/bill.csv -dry-run
```

## 真实输出

完整回显见 `raw/run-2026-12-13.txt`。关键几行：

```
# 原理版 principle/main.go
对象存储 量 +2700  价 +0  交叉 +0  Δ +2700
数据库 量 +0  价 +1000  交叉 +0  Δ +1000

# 原理版 two-month：总额 +45350（+37.8%），单位成本 +26.4%
量驱动 +26350 元 / 价驱动 +1000 元 / 新增服务 +18000 元
本月无标签成本 26000 元，占总额 15.7%

# 生产版 production/main.go（bill.csv）
本月总额 165350 元，545000 单 → 单位成本 0.30 元/单
归因覆盖率 84.3%（目标 ≥95%）；无主成本 26000 元
下月预算 = 165350 × (1+6%) + 6000 = 181271 元
```

注意两处**口径不同**，不是数字矛盾：

- `two-month` 的覆盖率按「本月 7 行里无主占 15.7%」算；`production` 按「本月 CSV 里无主占 15.7% → 覆盖 84.3%」算，同一批数、两种表达。
- `two-month` 的预算基线用「近两月均值 142675」，得 157236；`production` 用「本月 165350」，得 181271。基线与增长假设是参数，不是实测值，换参数就换结果。

## 失败路径

`bill-bad.csv` 里 `qty="很多"`，生产版按真实报错退出：

```
读账单失败： 第 2 行 qty="很多" 不是数字：strconv.ParseFloat: parsing "很多": invalid syntax
exit status 1
```

账单文件不存在时：

```
读账单失败： open production/nope.csv: no such file or directory
```

## 浮动说明

账单明细是按真实云账单 CSV 格式自造的样例数据（服务名、用量、单价见 `production/bill.csv`），不是任何公司的真实账单；数字用来演示口径，可逐字复跑。阈值（覆盖率 95%、增长假设 6%）是治理参数，需按自身账单校准。
