# 18.6-fencing：脑裂、多数派与 fencing 令牌

[18.6 脑裂与防护](../../../v2/L1-分布式原理/18-数据复制/18.6-脑裂与防护.md) 的配套代码。三部分都能独立跑，输入是同一条时间线：旧主 A（token=1）在 t=1..13 每秒写一笔，新主 B（token=2）从 t=11 起写同一批 key。

## 1. 原理版：真实 HTTP 存储层的 token 检查（纯 Go，标准库）

```bash
cd principle
go vet ./...
go run .          # 输出见 raw.txt（本机）/ raw-remote.txt（远程）
```

存储层把 epoch 写在临时目录的文件里，提升时先升到 2；每次写都读文件比较 token 和 epoch，旧 token 返回 403。`httptest.NewServer` 起的是真实 HTTP 服务，不是内存 map。

## 2. 多数派判定（纯 Go，标准库）

```bash
cd quorum
go run .          # 输出见 raw.txt（本机）/ raw-remote.txt（远程）
```

按 `alive >= n/2+1` 算能否写；见证者只计入 alive，不存数据。

## 3. 生产版：MySQL 8.0.46 存储层检查

远程服务器 Linux x86_64，镜像 `mysql:8.0.46`，容器 `luban186-mysql-fence`，端口 13311，库 `luban186`。

```bash
docker run -d --name luban186-mysql-fence -p 13311:3306 \
  -e MYSQL_ROOT_PASSWORD='Luban186Fence!' mysql:8.0.46
MYSQL_PORT=13311 MYSQL_PW='Luban186Fence!' bash production/run.sh
```

脚本只创建并清理 `luban186` 库里的 `kv` / `epoch_state` 两张演示表，末尾回退到 epoch=1、20 个 key 全部归零；不动其他库。真实回显见 `production/raw-prod.txt`。

## 三处数字对账

| 场景 | 原理版（Go） | 生产版（MySQL） |
|---|---|---|
| 无 fencing | 旧主 13 写全接受，重复 3 笔 / 300 元 | 同左 |
| 先加 epoch 再提升 | 接受 10、拒绝 3、重复 0 | 同左 |
| 顺序写反 | 接受 11、拒绝 2、重复 1 笔 / 100 元 | 同左 |
| 多数派（少数派停写） | 重复 0 | — |

浮动说明：场景由脚本固定，数字不随机器变化；本机 Go 1.27.1/darwin/arm64 与远程 Go 1.24.5/linux/amd64 的 Go 输出逐字一致。MySQL 输出只记录 `ROW_COUNT()` 和账本值，不记录耗时，因此也不随机器变化。
