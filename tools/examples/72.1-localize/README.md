# 72.1-localize：地址、姓名、电话与度量衡本地化示例

[72.1 多语言与本地化](../../../v2/L4-组件与技术/72-国际化与多地域/72.1-多语言与本地化.md) 增补小节「地址、姓名、电话与度量衡本地化」的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库和网络；用「地址模板 / 姓名顺序 / E.164 电话 / 度量衡换算」四组数据把格式化口径跑一遍，并展示位数不符被拒。
- `prod/`：PostgreSQL 16.16 的可运行生产版：`address_template`、`name_order`、`phone_rule`、`unit_convert` 四张规则表，函数 `format_address`、`normalize_phone`、`convert_unit`、`display_name`。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/72.1-localize` |
| `principle/main.go` | 纯 Go 演示：DE/US/JP 地址模板、CN/US/JP 姓名展示与排序键、E.164 规范化（去前导 0 + 国家码）、DE 短号码被拒、0.5 kg €5.99 折算 €/lb |
| `prod/schema.sql` | 规则表 `address_template`、`name_order`、`phone_rule`、`unit_convert`；函数 `format_address`、`normalize_phone`（位数校验）、`convert_unit`（未知换算报错）、`display_name`（plpgsql，展示顺序与排序键分离） |
| `prod/flow.sql` | 6 段流程：三国地址模板渲染、姓名展示与排序键、四国电话 E.164、位数不对/未知地区/未知单位报错、0.5 kg→1.1023 lb 与单位价 11.98→26.41、规则表内容 |
| `run.sh` | 一键复现：Go 原理版 + 拉 `postgres:16-alpine` 跑 schema 与 flow，结束时删除本轮容器 `luban721l-pg` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显（17 行） |
| `raw/02-prod.txt` | 生产版真实回显（39 行，含预期报错原文） |

## 跑法

需要 Docker（会启动 `luban721l-pg`，端口 127.0.0.1:15421，跑完删除容器和 `/tmp/luban721l-gocache`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16。

- 地址模板：同一份结构化地址，DE 输出 `Hauptstraße 12` / `10115 Berlin`，US 输出 `Market St 1` / `San Francisco, CA 94103`，JP 输出 `〒100-0001` / `Tokyo Chiyoda-ku Chiyoda 1-1`。
- 姓名：展示顺序按地区（US `Ellen Ripley`、CN `张明`、JP `山田花子`），排序键统一「姓 名」（`Ripley Ellen`、`张 明`、`山田 花子`）。
- 电话 E.164：DE `030 12345678` → `+493012345678`、US `(415) 555-2671` → `+14155552671`、JP `03-1234-5678` → `+81312345678`、CN `138 0013 8000` → `+8613800138000`；DE `12345` 报 `号码位数不符 DE: 国内有效号码 5 位，要求 9-11 位`。
- 失败路径：未知地区 `XX`、未知单位 `kg -> parsec` 均报错。
- 度量衡：0.5 kg 卖 €5.99 → €11.98/kg；同一件折合 1.1023 lb、单位价 26.41（原始 $5.43/lb 为原理版按 1 lb = 453.59237 g 的口算对照）；1 km = 0.6214 mile。