# 27.2 模块化单体 · 示例区

对应正文：[27.2 模块化单体](../../../v2/L2-架构风格/27-单体与模块化/27.2-模块化单体.md)。

两层演示放在同一目录：原理版是纯 Go 图分析，生产版是真 Go 工具链 + 真 MySQL，各自独立可跑。

## 前置

- 本机：Go 1.27.1（darwin/arm64）；远程：Ubuntu 24.04 / Go 1.24.5（linux/amd64）。
- Docker（仅生产版的数据库部分需要）：本机 29.9.2、远程 29.10.2；镜像 `mysql:8.0.46`。
- 除了标准库，不需要任何第三方 Go 依赖（`go.mod` 里无 require）。

## 原理版：三条规则扫依赖图

```bash
cd tools/examples/27.2-modular-monolith
go run .
```

真实输出（`raw/principle-local.txt`，远程 `raw/principle-remote.txt` 逐字一致）：

```
=== 修复前 ===
① 跨模块 internal 依赖: 1 处 [order/domain -> user/internal/secret]
② 模块级循环: 1 对 [order <-> payment]
③ 最高扇入: user/internal/secret 被 2 个包依赖
=== 修复后 ===
① 跨模块 internal 依赖: 0 处 []
② 模块级循环: 0 对 []
③ 最高扇入: common/money 被 1 个包依赖
```

输入是 `main.go` 里写死的边表（修复前 4 条、修复后 4 条），输出可完全手算；换边表即换结论。

## 生产版一：把规则写进 CI（真扫描 Go 源码）

```bash
cd tools/examples/27.2-modular-monolith/production
go build -o /tmp/guard272 .              # 编译成二进制，拿到真实退出码
/tmp/guard272 -root fixture-bad          # 违规：退出码 2
/tmp/guard272 -root fixture-bad -dry-run # 只报告：退出码 0
/tmp/guard272 -root fixture-good         # 干净：退出码 0
/tmp/guard272 -root /tmp/nope-272        # 配置错：退出码 1
cd fixture-bad && go build ./...         # Go 编译器本身也拒绝跨模块 internal
cd ../fixture-good && go build ./...     # 修复后能编译
```

真实输出见 `raw/production-local.txt`；远程 Go 1.24.5 上四条退出码（2/0/0/1）逐字一致。
`fixture-bad` 里放了两处违规：order 读 user 的 `internal/secret`，以及 order 与 payment 的模块级循环。
`fixture-good` 里 order 改走 `user/api`、payment 不再回调 order，两处违规都消失。

## 生产版二：数据隔离（真 MySQL 最小权限）

```bash
# 在两端各起一个全新容器（名字 luban272-mysql，端口 56392），不碰已有容器
docker run -d --name luban272-mysql \
  -e MYSQL_ROOT_PASSWORD=luban272root -p 56392:3306 mysql:8.0.46

# 建两个 schema、两张表、一个只授权 order schema 的只读用户
docker exec -i luban272-mysql mysql -h127.0.0.1 -uroot -pluban272root <<'SQL'
CREATE DATABASE IF NOT EXISTS lab272_order;
CREATE DATABASE IF NOT EXISTS lab272_user;
CREATE TABLE IF NOT EXISTS lab272_order.orders (id INT PRIMARY KEY, amount INT NOT NULL);
CREATE TABLE IF NOT EXISTS lab272_user.users (id INT PRIMARY KEY, name VARCHAR(32) NOT NULL);
INSERT INTO lab272_order.orders VALUES (1, 9900) ON DUPLICATE KEY UPDATE amount=9900;
INSERT INTO lab272_user.users VALUES (1, 'alice') ON DUPLICATE KEY UPDATE name='alice';
CREATE USER IF NOT EXISTS 'o272'@'%' IDENTIFIED BY 'o272pw';
GRANT SELECT ON lab272_order.* TO 'o272'@'%';
FLUSH PRIVILEGES;
SQL

# 合法：只查自己 schema 的表 → id=1 amount=9900
docker exec -i luban272-mysql mysql -h127.0.0.1 -uo272 -po272pw lab272_order \
  -e "SELECT o.id, o.amount FROM orders o WHERE o.id=1;"

# 违规：跨 schema JOIN → ERROR 1142，退出码 1
docker exec -i luban272-mysql mysql -h127.0.0.1 -uo272 -po272pw lab272_order \
  -e "SELECT o.id, u.name FROM orders o JOIN lab272_user.users u ON o.id=u.id;"

# 可退：补授权，跨 schema JOIN 立即可用（id=1 name=alice）
docker exec -i luban272-mysql mysql -h127.0.0.1 -uroot -pluban272root \
  -e "GRANT SELECT ON lab272_user.* TO 'o272'@'%'; FLUSH PRIVILEGES;"
# 回收：回到受控状态
docker exec -i luban272-mysql mysql -h127.0.0.1 -uroot -pluban272root \
  -e "REVOKE SELECT ON lab272_user.* FROM 'o272'@'%'; FLUSH PRIVILEGES;"
```

真实输出见 `raw/db-local.txt` 与 `raw/db-remote.txt`（两端逐字一致，版本均 8.0.46）。

## 浮动说明

- 跨模块 import、模块级环、扇入是确定性结论，两台机器逐字一致。
- `go` 版本只影响 `go build` 的警告文字，不影响门禁退出码。
- MySQL 的 `ERROR 1142` 文案在 8.0.x 稳定；用户名/端口/库名按上面固定，复跑不会漂移。
- 远程新建的容器与 `/tmp/luban272-remote/` 按约定保留原状；删除需先列清单并经用户确认。
