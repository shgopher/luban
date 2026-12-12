# 44.4 压缩与编码：可复跑示例

对应正文：[44.4 存储引擎：压缩与编码](../../../v2/L4-组件与技术/44-数据库/44.4-压缩与编码.md)。

目录里只有脚本和文本回显；CSV / Parquet 等大文件由脚本现场生成，不入库。

## 环境

- 远程 Ubuntu 24.04.1，Linux 6.8.0-48-generic，Docker 29.10.2，Go 1.24.5。
- ClickHouse 镜像钉死 `clickhouse/clickhouse-server:24.8.14.39`；容器名 `luban444-ch`，库名 `luban444`，不碰同机其它实验。
- 压缩工具：系统自带 `gzip` 与 `zstd`。

## 原理版（本机可跑，不依赖任何服务）

```bash
cd principle
go run main.go          # 真实回显见 raw/principle-output.txt
```

## 生产版（远程 Linux 上跑）

```bash
bash setup.sh           # 拉镜像、起容器、打印 version() 与 ping
bash run.sh             # 建表、插 200000 行、导出 CSV/Parquet、跑失败路径与回滚
bash timing.sh          # 同一份 CSV 跑 gzip -9 / zstd -3 / zstd -19，记录真实耗时
bash teardown.sh        # 删库、删容器；触发条件见正文
```

`sql/01-codecs.sql` 建表与插数，`sql/02-failures.sql` 是四条会真的报错的建表语句。
`run.sh` 把每条报错分别写进 `raw/failure-*.txt`，不会中断后续步骤。

## 原始回显索引

| 文件 | 内容 |
|---|---|
| `raw/principle-output.txt` | Go 原理版：字典 / 位打包 / RLE / Delta 的手算数字 |
| `raw/ch-version.txt` | ClickHouse 版本 |
| `raw/setup.txt` | 行数 200000 |
| `raw/codec-sizes.txt` | 8 列各自的 `compression_codec`、压缩/未压缩字节数 |
| `raw/total.txt` | 整表压缩合计：1709489 / 27600438，16.15× |
| `raw/generic-compression.txt` | 同样 8 列的 CSV 与 gzip/zstd 后字节数 |
| `raw/timing.txt` | 三种通用压缩的真实耗时 |
| `raw/parquet.txt`、`raw/parquet-settings.txt` | Parquet 各压缩方式的字节数、默认值与大写报错 |
| `raw/failure-*.txt` | Delta 用在 String、T64 用在 Float64、ZSTD(99)、CODEC(RLE) 四条真实报错 |
| `raw/alter-and-rollback.txt` | 改 codec 与改回的真实回显 |

## 浮动说明

- `data_compressed_bytes` 与部件合并状态有关；脚本已执行 `OPTIMIZE TABLE ... FINAL`，换机器重跑时若未合并，数字会不同。
- `timing.txt` 是单次实测，CPU 型号、负载、磁盘都会让它漂；结论只看 gzip -9 与 zstd -19 的量级差，不把秒数当承诺。
- Parquet 的 `output_format_parquet_compression_method` 默认值在本版本就是 `zstd`，所以默认导出与显式 `zstd` 字节数相同；这是实测结果，不是笔误。
- `CODEC(RLE)` 在 ClickHouse 24.8.14 报 `Unknown codec family: RLE`；RLE 的思想在原理版手算，不在这一版的 codec 列表里。
