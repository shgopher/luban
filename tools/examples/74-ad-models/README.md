# 74-ad-models：广告系统的五个推演模型

[74 广告与营销架构](../../../v2/L4-组件与技术/74-广告与营销架构/74.1-广告系统全景.md) 各节的配套代码（Go，仅标准库），每个子目录一个 `main.go`，对应一节：

| 子目录 | 对应节 | 跑法 |
|---|---|---|
| `74.1/` | 74.1 广告系统全景（四段数据流） | 原理版 `go run ./74.1`；生产版 `bash` 按 `74.1/production/README.md` 的 Docker 命令跑（nginx 1.27.4 + Go + Redis 8.10.2） |
| `74.2/` | 74.2 定向与人群（集合运算 100 万设备仿真） | `go run ./74.2`；手算最小例子 `go run ./74.2/tiny` |
| `74.2-prod/` | 74.2 生产版（Redis 8.10.2 位图 BITOP） | `cd 74.2-prod && REDIS_ADDR=127.0.0.1:16379 go run .`（详见 `74.2-prod/README.md`） |
| `74.3/` | 74.3 竞价与计费（eCPM 折算、一价/二价、预算平滑、Redis 生产版） | `go run ./74.3`（详见 `74.3/README.md`） |
| `74.4/` | 74.4 归因与反作弊（五种归因、窗口、反作弊模拟） | `go run ./74.4`；原理版 `go run ./74.4/principle`；生产版 `bash 74.4/production/verify.sh`（PostgreSQL 16 Docker，详见 `74.4/production/README.md`） |
| `74.5/` | 74.5 预算频控与效果衡量（频控边际账、holdout 增量、预算平滑） | `go run ./74.5`；生产版 `bash 74.5/production/verify.sh`（Redis 8.10.2 Docker，详见 `74.5/production/README.md`） |

根目录的 `raw-74.N.txt` 是各节的原始输出；`raw-74.1.txt` 与 `raw-74.1-production.txt` 是 74.1 原理版与生产版（nginx 1.27.4 + Go 1.27.1 + Redis 8.10.2，远程 Ubuntu Docker，2026-12-18）的真实回显，`raw-74.1-cleanup.txt` 是验证后清理回显；`raw-74.2-prod.txt` 与 `raw-74.2-prod-failures.txt` 是 74.2 生产版 Redis 8.10.2 的正常回显与三条失败路径 / 回滚回显（远程 Ubuntu Docker，2026-12-18）；`74.4/principle/raw.txt` 与 `74.4/production/raw/` 是原理版与 PostgreSQL 16 生产版的真实回显（远程 Ubuntu Docker，2026-12-18）；`74.5/production/raw/verify.txt` 是 74.5 生产版 Redis 8.10.2 的 8 个子命令真实回显（同环境）。参数（填充率、CTR/CVR、预算、CPM）都是代码顶部的常数，换成自己系统的值即可重算。
