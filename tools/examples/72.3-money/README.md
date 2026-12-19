# 72.3-money：多币种与汇率

[72.3 多币种与汇率](../../../v2/L4-组件与技术/72-国际化与多地域/72.3-多币种与汇率.md) 的配套代码。

## 目录

| 路径 | 是什么 | 对应正文 |
|---|---|---|
| `code/principle/main.go` | 五十多行原理版：float 的 1.005、逐行 vs 合计、最大余数法、JSON 2^53 | 「原理版：五十多行 Go 把四个坑跑出来」 |
| `code/cmd/money/main.go` | 全量实测 A：五种舍入、A5 分摊用例表、A6 一万笔累加 | 「坑二」「坑三」 |
| `code/cmd/fx/main.go` | 实测 B：方向、三角、往返、跨周末 as_of | 「汇率：先问方向，再问时间」 |
| `code/c-postgres.sql` | 实测 C：float8 vs numeric、round 语义、numeric(19,4) 溢出、C7 SQL 版分摊 | 「生产版」 |
| `iso-check.py` | 实测 D：SIX ISO 4217 与 CLDR 交叉比对 | 「exponent 不是常数」 |
| `raw/` | 两份原件（ECB、SIX、CLDR、er-api）与本轮真实输出 | 「可验」 |

## 跑法

```bash
# 金额与汇率（Go 1.27.1；没装 Go 就用镜像）
cd code
go run ./principle
go run ./cmd/money
go run ./cmd/fx ../raw/ecb-hist-90d.xml ../raw/erapi-usd.json

# 币种表交叉比对（只用标准库）
cd .. && python3 iso-check.py

# PostgreSQL 16 实验
docker run -d --rm --name pg73 -e POSTGRES_PASSWORD=pg -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16-alpine
sleep 15
docker exec -i pg73 psql -U postgres -f - < code/c-postgres.sql
```

不想在本机装 Go 时，用容器跑同一条命令：

```bash
docker run --rm -v "$PWD:/w" -w /w/code -e GOTOOLCHAIN=local golang:1.27.1-bookworm go run ./principle
```

## 本轮真实输出

环境：macOS arm64 / Docker 29.9.2 / `golang:1.27.1-bookworm`（go1.27.1 linux/arm64）/ `postgres:16-alpine`（PostgreSQL 16.16 aarch64）/ python3。

- `raw/a-money.txt` —— `go run ./cmd/money`（68 行）
- `raw/b-fx.txt` —— `go run ./cmd/fx raw/ecb-hist-90d.xml raw/erapi-usd.json`
- `raw/c-postgres.txt` —— `psql -f code/c-postgres.sql`
- `raw/d-iso4217.txt` —— `python3 iso-check.py`
- `raw/fetch-meta.txt` —— 数据原件抓取时间与 sha256

数字会漂的地方：ECB / er-api 是外部数据，隔天重抓 `as_of` 就变，`b-fx.txt` 里的 bps 跟着变；`a-money.txt`、`c-postgres.txt` 只依赖代码与数据库版本，可复现。