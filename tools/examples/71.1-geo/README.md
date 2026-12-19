# 71.1-geo：地理编码与坐标系统

[71.1 地理编码与坐标系统](../../../v2/L4-组件与技术/71-地理位置服务/71.1-地理编码与坐标系统.md) 的配套代码与原始输出。

## 原理版 + 四组实测（Go，只用标准库）

```bash
cd tools/examples/71.1-geo/code
go run ./cmd/handcalc    # 原理版：一次加偏的六步中间量，对应正文的手算表
go run ./cmd/offset      # 实测 A：10 城 WGS84→GCJ-02 偏移（东向/北向/合成/方位角）
go run ./cmd/inverse     # 实测 B：迭代收敛 + 往返漂移
go run ./cmd/storage     # 实测 C：float32 / int32 定点 / 字符串的量化误差
go run ./cmd/mercator    # 实测 D：3857 平面距离与半径圈选误差
go run ./cmd/compliance  # 增补「测绘与地图合规」：审图号格式/年份、发布配置闸门、坐标系混用量化、人工复核清单
```

`internal/geo` 是坐标换算内核。环境：Go 1.27.1（Docker `golang:1.27.1-bookworm`），`go.mod` 声明 `go 1.27.1`。

## 生产版（PostgreSQL 16）

```bash
cd tools/examples/71.1-geo/prod
./run.sh        # 起 postgres:16-alpine → 灌 prod.sql → 打印真实输出 → 删容器
```

`prod.sql` 里三段值得单独看：建表（int32 定点 + `crs`）、失败路径 A（把 GCJ-02 当 WGS84 入库，围栏误判）、失败路径 B（用 3857 平面米做 1 km 圈选，950 m 那一圈全漏），以及可退（`crs_version` 双写 / 删列回滚）。

## raw/

| 文件 | 内容 |
|---|---|
| `raw/a-offset.txt` | 实测 A 全量输出（10 城 + 周边采样 + 三套互差） |
| `raw/b-inverse.txt` | 实测 B 全量输出（迭代收敛、往返漂移、BD-09 残差） |
| `raw/c-storage.txt` | 实测 C 全量输出（五种存法、14 点样本、float32 纬度效应） |
| `raw/d-mercator.txt` | 实测 D 全量输出（3857 膨胀倍数、半径圈选） |
| `raw/e-handcalc.txt` | 原理版单点手算的完整输出 |
| `raw/f-prod.txt` | 生产版 PostgreSQL 16.16 的完整 `psql` 输出 |
| `raw/g-compliance.txt` | 合规自检程序完整输出（审图号校验、发布配置 PASS/FAIL、坐标系混用量化） |

正文里的每个数字都能在这七个文件里对上；改代码后重跑命令即可刷新。