# 26.2 依赖倒置 · 示例区

对应节：[26.2 依赖倒置](../../../v2/L2-架构风格/26-分层与依赖/26.2-依赖倒置.md)。

本目录有两层演示，业务层代码逐字相同，只有组装点不同：

| 层 | 目录 | 真实依赖 | 跑法 |
|---|---|---|---|
| 原理版 | `principle/` | 标准库 + 真实文件（JSON Lines），不用内存 map | `cd principle && go run .` |
| 生产版 | `production/` | MySQL 8.0.46 + GORM v1.31.2 / driver v1.6.0 + 真 HTTP 网关 | 见下 |

## 原理版

```bash
cd principle
go vet ./...
go run .
```

真实回显：`raw/principle-raw.txt`。六行输出依次是：注册成功、重复注册、格式错误、短信文件、换实现后的错误、用户文件行数。换实现只改了 `main()` 里组装那一行，业务代码和接口一个字没动。

## 生产版

前置：本机 Docker（或已有 MySQL 8.0），端口 56396 空闲；网关端口 28080 空闲。

```bash
# 1. 起库（只新建，不删任何已有对象）
docker run -d --name luban262-mysql \
  -e MYSQL_ROOT_PASSWORD=example -e MYSQL_DATABASE=dip262 \
  -p 56396:3306 mysql:8.0.46

# 2. 起短信网关替身（真 HTTP 服务，尾号 9 返回 500）
cd production
go run ./gateway -addr 127.0.0.1:28080 -spool sms-spool.log

# 3. 编译后跑（先 build，退出码不被 go run 包装）
go build -o /tmp/dip262-prod .
/tmp/dip262-prod -phone 13800000001      # 正常
/tmp/dip262-prod -reset >/dev/null
/tmp/dip262-prod -phone 13800000009      # 短信网关 500
/tmp/dip262-prod -reset >/dev/null
/tmp/dip262-prod -gateway http://127.0.0.1:28081 -phone 13800000002  # 网关不可达
/tmp/dip262-prod -dsn 'root:wrong@tcp(127.0.0.1:56396)/dip262?charset=utf8mb4&parseTime=True&loc=Local'  # rc=2
/tmp/dip262-prod -dry-run                # 只读检查
/tmp/dip262-prod -reset                  # 可退
```

真实回显：`raw/production-raw.txt`（本机 Go 1.27.1 darwin/arm64）、`raw/production-remote-raw.txt`（远程 Go 1.24.5 linux/amd64）。两端 `U160000-0001` / `U160000-0009` / `U160000-0002`、三条错误文案、dry-run 与 reset 读数逐字一致；仅 MySQL 鉴权报错里的客户端 IP 随环境变化（本机 `192.168.65.1`，远程 `172.17.0.1`）。

## 浮动说明

- 用户 ID 里的 `160000` 来自 `-fixed-time`（默认 `2026-10-24T16:00:00Z`）；尾号四来自手机号。固定这两个值，输出才可逐字复跑。
- `go.sum` 已入库；GORM 与 MySQL 驱动版本钉在 `production/go.mod`。
- 远程只在新建目录 `/root/luban262-review-20261213/`、新容器 `luban262-mysql`（56396）与新网关进程，未删除任何已有对象。
