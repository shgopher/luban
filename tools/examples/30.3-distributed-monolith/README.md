# 30.3 分布式单体反模式 · 示例区

对应正文：[30.3 分布式单体反模式](../../v2/L2-架构风格/30-微服务/30.3-分布式单体反模式.md)

两层演示分开跑：原理版只算发布锁步率 / 同步跳数 / 写者数；生产版起两个真 HTTP 服务并连一个真 MySQL 8.0.46，验证联合发布、回滚、共享表覆盖和连接失败。

## 目录

- `principle/main.go`：标准库最小实现，`go run main.go`。
- `production/main.go`：两个 HTTP 服务（order 38031、pricing 38032）+ `database/sql` + `github.com/go-sql-driver/mysql v1.9.3`。
- `raw/principle-raw.txt`：本机原理版逐字回显。
- `raw/production-remote-raw.txt`：远程 Linux 五组回显（含真实退出码）。
- `raw/production-local-raw.txt`：本机 Darwin 五组回显，与远程逐字一致。
- `raw/onex-counts.txt`：onex master tarball 目录计数复核。

## 跑法

```bash
# 原理版：无需任何组件
cd principle && go run main.go

# 生产版：先起 MySQL（本机或远程都行，端口 33303）
docker run -d --name luban303-mysql \
  -e MYSQL_ROOT_PASSWORD=lab303pass -p 33303:3306 \
  docker.m.daocloud.io/library/mysql:8.0.46
docker exec luban303-mysql mysql -uroot -plab303pass -e \
  "CREATE DATABASE IF NOT EXISTS lab303; USE lab303; \
   CREATE TABLE IF NOT EXISTS products (id INT PRIMARY KEY, price INT NOT NULL, writer VARCHAR(32) NOT NULL); \
   INSERT INTO products VALUES (1,100,'init') ON DUPLICATE KEY UPDATE price=100, writer='init';"

cd ..
go build -o lab303 ./production
./lab303 -mode dry-run
./lab303 -mode release
./lab303 -mode release -fail-service pricing      # 注入 500，自动回滚，退出码 3
./lab303 -mode shared-write                      # 两个服务写同一行，后写覆盖先写
./lab303 -mode shared-write -dsn 'root:lab303pass@tcp(127.0.0.1:33304)/lab303?parseTime=true'  # connection refused，退出码 2
```

远程复跑：本机交叉编译 `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o lab303-linux ./production`，`scp` 到远程 `/tmp/luban303-lab303/lab303` 后执行同一组命令。远程只创建容器、库表、临时目录与二进制；**未删除任何远程对象**。

## 关键回显

```text
=== release-ok ===
deploy order    -> HTTP 200 order deployed
deploy pricing  -> HTTP 200 pricing deployed
联合发布成功：order=deployed pricing=deployed

=== release-fail ===
deploy pricing  -> HTTP 500 pricing deploy failed (injected 500)
联合发布失败：1/2 成功；回滚已成功的服务 [order]
rollback order    -> HTTP 200 order rolled back
rc=3

=== shared-write ===
order   写 price=180: HTTP 200 ... row now price=180 writer=order
pricing 写 price=90:  HTTP 200 ... row now price=90 writer=pricing
最终行: price=90 writer=pricing（先写的 180 被覆盖）
```

## 浮动说明

- `principle` 的输出是整数与固定两位小数，不随机器漂。
- `production` 的 HTTP 状态码、回显文字与退出码固定；端口 38031/38032/33303 被占用时启动失败，换端口需同时改 `-order-port` / `-pricing-port` / DSN。
- `shared-write` 故意按订单 → 计价顺序写；若改成并发，最终 writer 会随调度变化。正文与 raw 都用固定顺序，保证可复跑。
- onex 计数钉在 master 分支 tarball（2026-12-13 复核）；仓库继续提交后数字可能变化，复跑命令见 `raw/onex-counts.txt`。
- 实验库密码只用于本地/远程实验，不是用户账号密码；不要写进生产配置。
