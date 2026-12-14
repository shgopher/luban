# 26.4 洋葱架构 · 两层演示

对应章节：[26.4 洋葱架构](../../../v2/L2-架构风格/26-分层与依赖/26.4-洋葱架构.md)

两层各自独立可跑：原理版不依赖数据库，生产版不依赖原理版代码，两者用同一组账户（A=90000、B=5000 分，手续费 100 BPS=1%）。领域层代码逐字相同，只有仓储/通知/事务的实现放在最外圈。

## 原理版：四层 + 真实文件仓储

```bash
cd principle && go run .     # Go 1.21+，无需数据库
```

回显（见 `raw/principle-local.txt`，远程 Linux Go 1.24.5 见 `raw/principle-remote.txt`，四条业务读数逐字一致）：

```text
  [通知] A: 转出 10000 分，手续费 100 分
A → B 成功：A 余额 79900，B 余额 15000，手续费 100
C → B 失败：账户已冻结
D → B 失败：余额不足
A → A 失败：不能给自己转账
```

仓储落在系统临时目录的 `onion264-accounts.txt`（每次运行先覆盖为初始值）。它是一份真实文件，不是内存 map；领域模型不认识文件路径，只认识 `AccountRepo` 接口。

## 生产版：MySQL 8.0.46 + GORM v1.31.2 + 真事务

前置：Docker 或已有 MySQL 8.0，端口 56399 空闲。

```bash
docker run -d --name luban264-mysql \
  -e MYSQL_ROOT_PASSWORD=example -e MYSQL_DATABASE=onion264 \
  -p 56399:3306 mysql:8.0.46

cd production && go build -o /tmp/onion264-prod .
/tmp/onion264-prod -case seed        # 恢复 5 个账户的初始余额
/tmp/onion264-prod -case normal       # 正常转账 rc=0
/tmp/onion264-prod -case frozen       # 冻结账户 rc=1
/tmp/onion264-prod -case insufficient # 余额不足 rc=1
/tmp/onion264-prod -case self         # 自转账 rc=1
/tmp/onion264-prod -case missing      # 账户不存在 rc=1
/tmp/onion264-prod -case rollback     # 第二笔 Save 失败 → 整笔回滚，A 保持 90000，rc=1
/tmp/onion264-prod -case notify-fail  # 通知失败但转账已提交，A=79900/B=15000，rc=0
/tmp/onion264-prod -case dry-run      # 只算不写 rc=0
/tmp/onion264-prod -case show         # 打印全部余额
/tmp/onion264-prod -dsn 'root:wrong@tcp(127.0.0.1:56399)/onion264?charset=utf8mb4&parseTime=True&loc=Local' -case normal  # rc=2
```

真实回显见 `raw/production-local.txt`（本机 Go 1.27.1 / macOS）与 `raw/production-remote.txt`（远程 Linux 6.8 / Go 1.24.5，交叉编译后执行）。除错误 DSN 里的客户端 IP 随环境变化，各 case 逐字一致。关键几行：

```text
case=normal from=A to=B amount=10000
  成功：from=79900 to=15000 fee=100
  A balance=79900 frozen=false
  B balance=15000 frozen=false

case=rollback from=A to=FORCEFAIL amount=10000
  失败：注入的第二笔 Save 失败
  A balance=90000 frozen=false     ← 第一笔 Save 已被事务回滚

case=notify-fail from=A to=B amount=10000
  失败：转账成功但通知失败: 通知服务不可达
  A balance=79900 frozen=false     ← 通知在提交之后，不影响已提交的转账
```

## 可退与清理

- 数据回滚：`/tmp/onion264-prod -case seed` 幂等覆盖全部账户，不需要删表。
- 演练后如需停掉示例数据库：`docker stop luban264-mysql`（不删除容器，便于下次复跑）。
- 远程只在新建的 `/tmp/luban264-principle/` 目录与新建容器 `luban264-mysql`（56399）里操作；未删除远程任何已有对象。

## 版本与浮动说明

- Go 本机 1.27.1（darwin/arm64），远程 1.24.5（linux/amd64）；GORM v1.31.2 + mysql driver v1.6.0，go.sum 钉死。
- 手续费按整数分计算：`fee = amount * BPS / 10000`，10000 分 × 100 / 10000 = 100 分，两端无浮点漂移。
- `dry-run` 只读内存里的初始余额，不连表写库；错误 DSN 的 IP 由 MySQL 按连接来源填写，不是可固定的数字。
