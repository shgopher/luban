# 37.3-sharding：分片与分区的两层演示

[37.3 分片与分区](../../../v2/L3-质量属性/37-扩展性/37.3-分片与分区.md) 的配套示例。分两层：

- `principle/main.go`：不连数据库，100 万个固定哈希 key 算出扩容搬家比例、虚拟节点均匀度、跨片分页放大倍数。
- `production/main.go`：真连 MySQL 8.0.46，演示原生 `PARTITION BY HASH` 的分区裁剪、两个库之间的路由、双写失败与回退。

环境：Apple M1 / macOS 15.6 / Go 1.27.1 / Docker 29.9.2 / MySQL 8.0.46（`docker.m.daocloud.io/library/mysql:8.0.46`）/ `github.com/go-sql-driver/mysql` v1.9.3。

## 一、原理版：纯 Go，不用装数据库

```bash
cd tools/examples/37.3-sharding/principle
GO111MODULE=off go run main.go        # 约 1 秒，见 raw/principle-2026-12-13.txt
```

输出四组数字：4→5 取模搬家 79.96%（理论 80%）、一致性哈希 24.31%；4→8 两者都约 50%；1000 个虚拟节点把负载收到 24.1%~25.4%；offset=10000 时 8 片读 80160 条只为返回 20 条（放大 4008 倍）。key 由 `crc32.ChecksumIEEE("user-<i>")` 加固定循环生成，无随机数，可逐行复跑。

## 二、生产版：两个真实 MySQL 库

先起库（本机两库用两个 schema 代替两台实例；连接、SQL、网络与错误回显都是真的）：

```bash
docker run -d --name luban373-mysql --rm \
  -e MYSQL_ROOT_PASSWORD=luban373 -e MYSQL_DATABASE=legacy \
  -p 13393:3306 docker.m.daocloud.io/library/mysql:8.0.46
# 等 mysqladmin ping 通，再建第二个库：
NO_PROXY='*' no_proxy='*' mysql -h127.0.0.1 -P13393 -uroot -pluban373 \
  -e 'CREATE DATABASE IF NOT EXISTS newshard;'

cd tools/examples/37.3-sharding/production
GOFLAGS=-mod=mod go run .             # 正常路径
GOFLAGS=-mod=mod go build -o /tmp/luban373-prod .
/tmp/luban373-prod -simulate-new-write-fail -cutover   # 失败路径，退出码 2
```

`routes.json` 钉死两个 DSN 和 `shards=2`；程序每次先 `DROP/CREATE` 自己的演示表，可反复跑。完整回显见 `raw/production-2026-12-13.txt` 与 `raw/production-failure-2026-12-13.txt`。

正常路径要点：

```text
  WHERE user_id=1        → 分区 p1
  WHERE user_id IN (1,2) → 分区 p1,p2
  物理段数量：4
  user_id=1 → newshard(B)
  查全部订单：legacy=2 条 + newshard=2 条，应用层归并得 4 条
【失败1】两片各自自增：legacy 新 id=1，newshard 新 id=1 → 全局撞号 true
【回退】dual_write=true / read_new_percent=0% → 当前读路由：100% legacy / 0% newshard
```

失败路径要点（新片 DSN 故意写错密码）：

```text
  新片写返回：Error 1045 (28000): Access denied for user 'root'@'192.168.65.1' (using password: YES)
  老片照常提交，当前 legacy=3 条 / newshard=2 条；差异 1 条
  校验不通过：拒绝切流，读仍 100% 走 legacy（可退）
```

退出码 2 是程序主动拒绝切流，`-cutover` 关掉则只告警不退出。`-dual-write=false -read-new-percent=0` 表示回退到只读老片。实验容器用完 `docker stop luban373-mysql` 即停（`--rm` 会在停止时移除容器）。

## 哪些数会漂

- `principle`：哈希是固定种子生成的，同一 Go 版本逐位一致；换 Go 版本后 `crc32` 仍稳定，但修改 `keyCount` 会改变百分比小数位。
- `production`：分区名 `p0..p3` 与版本号来自本机 MySQL 8.0.46；错误回显里的客户端 IP（`192.168.65.1`）是 Docker 网桥地址，换机器会变。行数每次运行前重建表，因此固定。
- 正文「1TB 备份 1.4 小时」「新增索引 1.85 小时」是 `1TB ÷ 200MB/s`、`(1TB + 57GB) ÷ 150MB/s` 的换算示例，不是本机压测结果；换硬件要按自己的实测带宽重算。
