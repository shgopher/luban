# 38.5 数据分级与脱敏 · 示例区

对应正文：[38.5 数据分级与脱敏](../../v2/L3-质量属性/38-安全/38.5-数据分级与脱敏.md)

两层演示分开放：

| 目录 | 层 | 跑法 | 前置 |
|---|---|---|---|
| `principle/` | 原理版 | `cd principle && go run main.go` | Go 1.27.1，标准库，无外部依赖 |
| `production/` | 生产版 | 见下 | Docker + `mysql:8.0.46`，go-sql-driver 不需要（全部 SQL 走 mysql CLI） |

## 原理版（`principle/main.go`）

- 输出：`principle/raw.txt`。
- 三项演示：去掉姓名后仍 k=1；泛化后 k=2、10/10 进入 ≥2 组；手机号无密钥哈希全量枚举 CPU 70 秒 / GPU 0.7 秒，HMAC 需要密钥。
- 手机号用测试号段 `13800138000`，避免真实号码。
- 数字会漂的地方：号段空间 `7.0e9` 是量级估计，CPU/GPU 速率是设定值不是实测哈希；正文已标注「估算」。k-匿名的分组数与疾病种类由代码固定数据决定，可复跑。

## 生产版（`production/setup.sql`）

启动与灌数：

```bash
docker run -d --name luban385-mysql \
  -e MYSQL_ROOT_PASSWORD=luban385demo \
  -e MYSQL_DATABASE=maskdemo \
  -p 13385:3306 mysql:8.0.46
# 等就绪
docker exec luban385-mysql mysqladmin ping -uroot -pluban385demo
docker exec -i luban385-mysql mysql -uroot -pluban385demo < production/setup.sql
```

复跑六条命令（与 `production/raw.txt` 一一对应）：

```bash
docker exec luban385-mysql mysql -ucs_read -pcs_demo_pw -D maskdemo -e "SELECT * FROM v_orders_masked;"
docker exec luban385-mysql mysql -ucs_read -pcs_demo_pw -D maskdemo -e "SELECT phone,id_card FROM orders LIMIT 1;"
docker exec luban385-mysql mysql -ucs_read -pcs_demo_pw -D maskdemo -e "SELECT * FROM v_orders_bad;"
docker exec luban385-mysql mysql -ucs_read -pcs_demo_pw -D maskdemo -e "SHOW TABLES;"
docker exec luban385-mysql mysql -ufinance_full -pfin_demo_pw -D maskdemo -e "SELECT id,customer_name,phone FROM orders WHERE id=1001;"
docker exec luban385-mysql mysql -uroot -pluban385demo -D maskdemo -e "REVOKE SELECT ON maskdemo.v_orders_bad FROM 'cs_read'@'%'; FLUSH PRIVILEGES;"
docker exec luban385-mysql mysql -ucs_read -pcs_demo_pw -D maskdemo -e "SELECT * FROM v_orders_bad;"
```

- 输出：`production/raw.txt`，六段真实回显，含两条失败路径（ERROR 1142）与一条可退（REVOKE 后立刻失效）。
- 版本钉死：MySQL 8.0.46（镜像 ID 与正文一致）。换 5.7 时 `CREATE USER` / `GRANT` 语法与错误码文本可能不同。
- 测试号段：`13800138000` / `13900139000` / `13700137000`，证件号是明显虚构的 18 位串。
- 端口 `13385` 若被占用，改 `-p` 映射即可；所有命令都走 `docker exec`，不依赖宿主机端口。
- 演示结束不清理容器与镜像（本地实验容器；如需重建，先 `docker stop` 再改名，不要直接 DROP 生产数据）。
