# 5.7 云厂商锁定与迁移 · 示例区

两层演示都在这里。**原理版**用一段固定输入的 Go 程序把迁移成本算成九行输出；**生产版**用 Docker 起两个 PostgreSQL 实例，真做一次导出与恢复，把「导出成功」和「恢复成功」之间的三条坑跑出来。

## 原理版

```bash
cd principle
go run main.go
```

源码只用标准库，输入固定为 50 TB / 出口 0.5 元每 GB / 有效带宽 1 Gbps / 6 人月 / 双跑 2 个月 / 年节省 12 万元。输出九行，sha1 `f27e690768b388517dc76ecc987c3f8a837d7f29`：

```text
egress_gb=51200
egress_cny=25600
transfer_days=4.74
labor_cny=180000
dualrun_cny=60000
total_cny=265600
saving_cny_per_year=120000
payback_years=2.21
decision=议价，不迁
```

三端交叉验证的原始回显：`raw/local-go1.27.txt`（本机 Go 1.27.1 darwin）、`raw/remote-go1.24.txt`（远程 Ubuntu Go 1.24.5 原生）、`raw/remote-docker-go1.24.txt`（远程原生编译静态二进制后，在 `alpine:3.20` 容器中运行）。三份逐字一致。远程容器的 Go 编译在 1 核高负载上被 OOM 中断（`exit=137`），因此采用「远程原生编译 + 容器内执行」，仍属远程 Docker 真跑。

## 生产版

```bash
bash run-local.sh          # 本地 Docker Desktop
# 远程（负载低时）：把 run-remote.sh 放到 /root/luban57-20261216/ 后 bash run-remote.sh
```

镜像钉在 `postgres:16-alpine`。脚本只创建 `luban57-a` / `luban57-b` 两张网络与 `luban57-a-db` / `luban57-b-db` 两个容器，使用端口 15432 / 15433。A 库预置 `orders` 表 1000 行、`order_summary` 视图和 `app_reader` 角色；然后做两次导出、两次失败恢复、一次修复恢复与校验。

关键结论与回显文件：

| 结论 | 回显 |
|---|---|
| A 库指纹 | `raw/03-a-checksum.txt`：`1000/50000.00/7b76e574cb16b507458878023be937b1` |
| 只导数据时报错但退出码 0 | `raw/05-fail-dataonly.txt`：`relation "public.orders" does not exist`，`exit=0` |
| 全量 dump 不含角色 | `raw/06-fail-role.txt`：`role "app_reader" does not exist`，`exit=1` |
| 先建角色再恢复 | `raw/07-create-role.txt`、`raw/08-restore-ok.txt`：`exit=0` |
| B 库指纹与 A 逐字一致 | `raw/09-b-checksum.txt` |
| 网络隔离探针 | `raw/14-net-probe.txt`：`--network none` 的 `exit=1`，接入 `luban57-a` 的 `exit=0` |
| 双跑期两个实例同时运行 | `raw/13-dualrun.txt` |

两个真实坑，复跑前先看：

1. 网络名 `luban57-a` 含连字符，`docker inspect -f '{{.NetworkSettings.Networks.luban57-a.IPAddress}}'` 会解析失败返回空串，必须用 `{{index .NetworkSettings.Networks "luban57-a" "IPAddress"}}`。
2. 本地 Docker Desktop 的用户态网络代理让两张自建 bridge 路由互通，从 B 容器连 A 的私网地址返回 `exit=0`（`raw/10-net-before.txt`）。这**不是**跨云网络隔离的证据；跨 VPC 未打通的具体报错标为未验证，缺 Linux Docker 与云账号。

## 清理（需明确确认后才执行）

下面是本次实验自建对象的清理命令，**默认不执行**。执行前先列出对象、说明影响并得到确认；不要删任何非本次创建的网络、容器、镜像或文件。

```bash
docker rm -f luban57-a-db luban57-b-db
docker network rm luban57-a luban57-b
# 导出文件与回显在 tools/examples/5.7-vendor-lockin/，属于交付物，不删
```

远程 `/root/luban57-20261216/` 是本次自建目录，含上传的 `main.go`、`main.bin`、`run-remote.sh` 与 `raw/`；保留供复跑，清理同样需要先确认。未删远程任何既有内容，SSH 使用公钥 BatchMode，口令未落盘。
