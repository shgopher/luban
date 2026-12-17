# 59.4-efficiency-improvement：效能改进方法（五步改进顺序）

对应节：[59.4 效能改进方法：五步改进顺序](../../../v2/L5-工程效能/59-研发效能度量/59.4-效能改进方法.md)。

两件交付物都在：原理版回答「九段价值流怎么手算、为什么只砍约束才有效、14+14 个样本能不能证明改善」，生产版回答「同一套基线怎么用 Apache DevLake v1.0.3-beta19 跑起来、看板在哪、启动会踩什么坑、怎么退」。

## 跑法

环境：原理版在本地 macOS arm64 + Docker Desktop 29.9.2 实跑（`golang:1.27.1-bookworm`，镜像 linux/arm64）；生产版在远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48，1 vCPU，1968 MB 内存，4 GB swap，Docker 29.10.2 / Compose v2）2026-11-22 实测。

```bash
# 原理版：两个只用标准库的 Go 程序，不需要 go mod
docker run --rm -v "$PWD/principle/vsm":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'
docker run --rm -v "$PWD/principle/experiment":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'

# 生产版：DevLake 官方镜像，4 个容器（mysql:8、devlake / devlake-dashboard / devlake-config-ui，均 v1.0.3-beta19）
cd production
bash run.sh        # 下载官方 compose/env、补低内存 override、up、等 /ready、验接口与 DORA 看板
bash failures.sh   # 失败路径：depends_on 不等 MySQL 的 panic / REST 根路径 404 / 内存水位
bash rollback.sh   # 可退：down 保留 3 个卷；加 --purge 删卷和 4 个镜像
```

若本机 docker 拉不到镜像，先 `docker pull golang:1.27.1-bookworm` 或 `docker pull devlake.docker.scarf.sh/apache/devlake:v1.0.3-beta19`。生产版默认把官方 compose 下载到 `/opt/devlake`，可用 `DEVLAKE_DIR=... bash run.sh` 换目录；主机需要至少 2 GB 内存 + 4 GB swap，否则 mysql 与 grafana 容易被杀。

## 真实输出

完整回显见 `raw/principle.txt`、`raw/production-run.txt`、`raw/production-failures.txt`、`raw/production-rollback.txt`。关键几行：

```text
# 原理版 principle/vsm/main.go（gofmt -l . 无输出）
总周期 211h（8.8 天）｜增值 31h｜等待 180h
流动效率 = 31 / 211 = 14.7%（等待占 85.3%）
约束（最大等待）= 等排期 96h，占全部等待 53.3%
假设 A：只把「等排期」砍一半 → 总周期 211h → 163h（-22.7%）
假设 B：只把「开发」提速一倍 → 总周期 211h → 203h（-3.8%）

# 原理版 principle/experiment/main.go（seed=10）
A 组（改动前）中位 42.9h，B 组（改动后）中位 31.6h
B 组中位数比 A 低 11.3h（26%）；均值低 18.2h（33%）
置换检验 p = 0.164（20000 次重排）；Bootstrap 95% 区间 [-4.7, 33.8] 小时
结论：不显著——不能排除运气
n ≈ 54 / 121 / 484

# 生产版 run.sh（远程 2026-11-22）
docker compose up -d 5 秒返回，4 个容器 Up；API 就绪 199s（/ready = 200）
/version → v1.0.3-beta19@210dcd4；/plugins 50 个；/blueprints 200
Grafana 搜 DORA：11 个 dashboard；稳态内存合计约 916 MiB，oom_kill 0
```

## 失败路径

```text
# 失败路径一：compose 不等 MySQL 就绪，devlake 启动即 panic（RestartCount=8）
  panic ... dial tcp 172.18.0.2:3306: connect: connection refused

# 失败路径二：照着老教程访问 /api/...，全部 404
  /api/* → 404；真正的路由在根路径（/health、/ready、/version、/blueprints、/pipelines、/plugins）
```

## 可退

`bash rollback.sh`：`docker compose down` 后容器为 0，保留 `devlake_mysql-storage`、`devlake_grafana-storage`、`devlake_devlake-log` 三个卷（约 805 MB），重来不用重新初始化；`bash rollback.sh --purge` 再删 3 个卷和 4 个镜像（约 6.728 GB）。线上回退同理：先 `down` 保留卷，确认要清数据再 `-v`。

## 会漂的数

- 两组样例的中位数、p 值、置信区间都由固定种子生成：`experiment/main.go` 里 `seed = 10`，改种子数字全变（正文提到 seed=59 时是 A 40.7h、B 46.1h、p=0.343）；原理版和生产版不对照这些随机数。
- 九段表的时长（2、6、2、1、20、14、14、96、56 小时）是示例估算，换成自己团队的数据时，表、手算对账、`vsm/main.go` 三处要一起改。
- 生产版的 `/ready` 就绪耗时（199s）、镜像体积（6.728GB）、内存水位与 swap 用量属于特定主机与网络条件，换机器每次跑都不同；正文只保留结论性数字，接口响应与退出码才是稳定判据。