# 30.9 服务治理平台 · 可复跑示例

对应节：[30.9 服务治理平台](../../v2/L2-架构风格/30-微服务/30.9-服务治理平台.md)。

两件事各跑一遍：**原理版**证明「按服务授权 + 审计 + 回滚」这段代码本身怎么动；**生产版**证明同一套规则写进真实配置中心后，平台挂了线上还能跑。

## 环境（版本钉死）

| 项 | 本机 | 远程复核 |
|---|---|---|
| Go | 1.27.1 darwin/arm64 | 1.24.5 linux/amd64 |
| Consul | `hashicorp/consul:1.20.5`（Docker 29.9.2，dev agent） | 未部署（只复核原理版） |
| 依赖 | 仅 Go 标准库 | 仅 Go 标准库 |

## 一、原理版：go run 就能跑

```bash
cd tools/examples/30.9-governance-platform
go run main.go
```

真实输出见 `raw.txt` 的「原理版」段。四行操作依次是：负责人改自己的服务 → 越权被拒 → 另一个负责人改自己的服务 → 管理员跨服务改。最后按审计里的旧值回滚，再模拟服务 SDK 直接读配置副本。

## 二、生产版：真组件、真写入、真失败

```bash
# 1 起 Consul（--rm：容器退出即清理；端口避开常用的 8500）
docker run --rm -d --name luban30-consul -p 18500:8500 \
  hashicorp/consul:1.20.5 agent -dev -client=0.0.0.0

# 2 等 leader 起来，再写入两条初始阈值
export CONSUL_ADDR=http://127.0.0.1:18500
curl --noproxy '*' -fsS -X PUT -d 1000 "$CONSUL_ADDR/v1/kv/gov/user-svc/limit"
curl --noproxy '*' -fsS -X PUT -d 800  "$CONSUL_ADDR/v1/kv/gov/order-svc/limit"

# 3 跑同一组操作（首次跑前清空 audit.jsonl）
cd production
rm -f audit.jsonl
go run main.go write alice user-svc 500
go run main.go write alice order-svc 3000     # 403：越权
go run main.go read  user-svc
go run main.go write bob   order-svc 2000
go run main.go write guest order-svc 100      # 403：用户不存在
go run main.go log

# 4 第三类失败：有人绕过平台直接改配置，回滚撞 CAS
curl --noproxy '*' -fsS -X PUT -d 2500 "$CONSUL_ADDR/v1/kv/gov/order-svc/limit"
go run main.go rollback 2                     # CAS 冲突
go run main.go rollback 2 --force             # 管理员强制回滚

# 5 平台不在，业务仍可读配置
go run main.go down order-svc

# 6 Consul 不可达时平台自己报错（不是静默成功）
CONSUL_ADDR=http://127.0.0.1:19999 go run main.go write bob order-svc 300
CONSUL_ADDR=http://127.0.0.1:19999 go run main.go read  order-svc
```

真实输出见 `raw.txt` 的「生产版」段。Consul 的 `ModifyIndex` 是单调递增的，重跑时会变；**判断依据是旧值 / 新值 / 403 / CAS 冲突这几类现象，不是索引的具体数字。**

## 不入库的东西

`production/audit.jsonl` 是每次运行生成的审计流水，属于运行产物，正文只引用 `raw.txt` 里粘贴的真实回显；`.cache/` 用于临时原始输出，交付前清理。

## 退出

```bash
docker stop luban30-consul   # --rm 会同时移除这个临时容器
```
