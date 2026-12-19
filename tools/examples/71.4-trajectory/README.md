# 71.4-trajectory：轨迹存储与查询

[71.4 轨迹存储与查询](../../../v2/L4-组件与技术/71-地理位置服务/71.4-轨迹存储与查询.md) 的配套代码。

## 目录

- `principle/` —— 原理版：把 5 个点编码成 28 字节的 delta+zigzag+varint，独立模块，`go run .` 直接跑，不需要数据库。
- `code/` —— 生产版与全部实测：`exp_a`（五种编码）、`exp_b`（抽稀）、`exp_c`（真 MySQL 两类查询）、`exp_d`（静止里程）、`exp_e`（精度与字节构成）。
- `raw/` —— 各实验的原始输出，正文里的每个数字都能在这里找到同源文件。

## 原理版

```bash
cd tools/examples/71.4-trajectory/principle
go run .
```

输出见 `raw/principle.txt`。

## 生产版（需要 MySQL）

MySQL 8.4.3 用 Docker 起，端口与正文一致（`127.0.0.1:16306`，缓冲池 128 MiB，关 binlog 免得磁盘被吃掉）：

```bash
docker run -d --name luban714-mysql \
  -e MYSQL_ALLOW_EMPTY_PASSWORD=yes \
  -p 127.0.0.1:16306:3306 \
  mysql:8.4.3 --innodb-buffer-pool-size=128M --skip-log-bin
```

等 10–20 秒让实例就绪，然后：

```bash
cd tools/examples/71.4-trajectory/code
export GOMODCACHE=$PWD/.cache/gomodcache
export GOCACHE=$PWD/.cache/gocache
go run . exp_c     # 会先 DROP 再 CREATE 库 ch71_track，别指向生产库
```

不要数据库的四个实验：

```bash
go run . exp_a     # 五种编码的体积 / 误差 / 编解码耗时
go run . exp_b     # DP 与在线距离阈值的抽稀对比
go run . exp_d     # 静止 1 小时的里程虚高
go run . exp_e     # 1e-6 与 1e-7 的字节构成
```

`CH71_DSN` 可以覆盖连接串（默认 `root:@tcp(127.0.0.1:16306)/?charset=utf8mb4`）；版本号由 `SELECT VERSION()` 从服务端读，不写死。

## 环境与浮动说明

- 实测环境：macOS arm64 / go1.27.1 / 2026-12-18；MySQL 8.4.3 在 Docker 里，客户端在宿主机上。
- **体积、误差、里程是确定性的**：合成轨迹 seed=42，换机器重跑应完全一致。若不一致，先看 `go.mod` 的 Go 版本与 `gen.go` 的种子。
- **耗时不是确定性的**：`exp_a/b/d/e` 的毫秒数随机器和负载漂；`exp_c` 的 P50 在同一台机器上两轮相差 <0.2 ms，P99 会有容器网络与调度的毛刺。
- MySQL 在容器里、客户端在宿主机上，每次往返多一层虚拟机边界，绝对时延比同机部署高 0.2–0.5 ms，比例关系不变。

## 清理

```bash
docker rm -f luban714-mysql
rm -rf tools/examples/71.4-trajectory/code/.cache
```

数据库文件没有入库；按 `exp_c` 里的建表语句或正文 SQL 块重建即可。