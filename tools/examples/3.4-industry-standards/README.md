# 3.4 行业规范：可运行示例

对应节：[3.4 行业规范：谁来管你、条款怎么落地、保留期怎么算](../../v2/需求/3-行业合规与外部约束/3.4-行业规范.md)

两层演示：

- **原理版** `principle/main.go`：纯标准库，五条固定记录走「法务冻结 → 保留期 → 能否删除」，回答「闸门怎么动」。
- **生产版** `production/setup.sql` + `production/run-remote.sh`：远程 Ubuntu 24.04.1 / Docker 29.10.2 / `postgres:16-alpine`（PostgreSQL 16.16），用数据库触发器把闸门真正挡在存储层，回答「怎么上线、怎么拦人、怎么退」。

## 跑法

```bash
# 原理版：本机
cd principle && GO111MODULE=off go run main.go

# 生产版：远程 Ubuntu + Docker（先起库，再灌 schema，再逐条试删）
bash production/run-remote.sh        # 脚本内启动 luban34-pg
docker exec -i luban34-pg psql -U postgres -d luban34 -f - < production/setup.sql
```

远程复跑（用户指定优先远程 + 远程 Docker，已在本机 go1.27.1/darwin、远程 Ubuntu24.04.1/go1.24.5 原生、远程 `alpine:3.20` 容器跑通）：

```bash
scp principle/main.go root@189.24.91.75:/root/luban34-20261216/
ssh root@189.24.91.75 'GO111MODULE=off go run /root/luban34-20261216/main.go'
ssh root@189.24.91.75 'CGO_ENABLED=0 GO111MODULE=off go build -o /root/luban34-20261216/retention-bin /root/luban34-20261216/main.go && docker run --rm -v /root/luban34-20261216:/work -w /work alpine:3.20 ./retention-bin'
```

## 真实输出

| 文件 | 内容 |
|---|---|
| `raw/local-principle.txt` | 本机 go1.27.1 原理版 8 行输出 |
| `raw/remote-native.txt` | 远程 Ubuntu24.04.1 / go1.24.5 原生原理版 |
| `raw/remote-docker.txt` | 远程 `alpine:3.20` 容器内跑静态二进制 |
| `raw/remote-postgres.txt` | 远程 Docker / PostgreSQL 16.16 全量回显：判定表、3 条保留期拒绝、1 条法务冻结拒绝、1 条审计日志拒绝、2 条成功删除、回滚演示 |

三端原理版输出 sha1 一致：`998619f5100188d3f2a335486c5201aa798b37ac`。
原理版与生产版的五条判定一致：可删 / 拒绝 / 拒绝 / 拒绝 / 可删，保留期分别为 3 / 3 / 10 / 30 / 30 年。

## 数字口径

- 反洗钱保留期按 **2026 年 1 月 1 日起施行的中国人民银行等三部门令〔2025〕第 11 号第四十四条**：客户身份资料与交易记录自业务关系 / 交易结束后至少保存 **10 年**。旧办法的 5 年口径已被废止，正文把这一点作为「条款会变，保留期要做成参数」的例证。
- 病历 15 / 30 年出自《医疗机构病历管理规定（2013 年版）》第二十九条；电商 3 年出自《电子商务法》第三十一条；PCI DSS 敏感认证数据授权后不得存储出自 PCI SSC FAQ #1280，审计日志 12 个月 / 最近 3 个月可即时查询出自 PCI DSS v4.0.1 控制项 10.5.1。
- 示例五条记录的年龄（1461 / 365 / 3287 / 11323 / 11323 天）取自远程 PostgreSQL 同一次会话，原理版按 365 天/年换算，生产版按 `interval` 计算，判定结果一致；天数只是构造数据，不是生产观测值。

## 边界

- 本地 / 远程都没有真实牌照、云账号或监管接口，生产版演示的是**存储层闸门**，不替代法务评审、测评或备案。
- `postgres:16-alpine` 的 digest 是 `sha256:74da1b01945a2d0fa0970e7fdcb172e5b8efc45f87d0ead19be6f95f0c0e663d`；复跑时若镜像升级，报错文案可能变化，判定语义不变。
- 远程只创建自建目录 `/root/luban34-20261216/`、容器 `luban34-pg` 与其中两张表，未删远程任何既有内容；清理命令只写在这里，待用户确认后执行。
