# 1.4 需求变更管理：变更账与门禁

对应节：[1.4 需求变更管理：基线、变更单、出口](../../../v2/需求/1-需求工程/1.4-需求变更管理.md)。

本示例分两层，回答两个不同问题：

- **原理版**（`principle/main.go`）：一条 3 人日变更直接加会超到 13 人日；等量交换后回到 10 人日；同一条变更从需求阶段到上线后的经典倍数量级是 3 / 12 / 30 / 105 / 300 人日。
- **生产版**（`production/main.go`）：把变更单的七个必填、八项影响、分级审批、四条通道和换出项写成 JSON 门禁，用真实退出码把不合格的单子挡在评审前。

## 目录

```text
1.4-change-control/
├── README.md
├── principle/main.go
├── production/
│   ├── main.go
│   ├── baseline.json
│   ├── cr-good.json
│   ├── cr-missing.json
│   ├── cr-emergency.json
│   └── cr-bad-swap.json
├── raw/
│   ├── remote-all.txt
│   ├── trace-remote.txt
│   └── local-principle.txt
├── run-remote.sh
└── trace-demo.sh
```

## 跑法

本机需要 Go 1.24+。示例目录没有 `go.mod`，命令里用 `GO111MODULE=off`。

```bash
# 原理版：本机
cd principle && GO111MODULE=off go run .

# 生产版：先编译再跑，go run 会把子程序退出码包成 1
cd production
GO111MODULE=off go build -o gate .
./gate -cr cr-good.json                    # 观察模式，exit 0，不写文件
./gate -cr cr-good.json -apply -ledger ledger.jsonl
./gate -cr cr-good.json -withdraw -ledger ledger.jsonl
./gate -cr cr-missing.json                 # exit 3
./gate -cr cr-emergency.json               # exit 6
./gate -cr cr-bad-swap.json                # exit 7

# 追溯小仓库：只创建指定目录和两个固定提交
sh trace-demo.sh /tmp/luban14-trace-demo
```

远程优先脚本使用公钥批量模式登录，不把口令写进命令或文件。只创建 `/root/luban14-20261216/` 下的自建目录与回显文件，Docker 容器都带 `--rm`。

```bash
# 在本机仓库根目录执行
scp -o BatchMode=yes -r tools/examples/1.4-change-control/. \
  root@189.24.91.75:/root/luban14-20261216/tools/examples/1.4-change-control/
ssh -o BatchMode=yes root@189.24.91.75 \
  'sh /root/luban14-20261216/tools/examples/1.4-change-control/run-remote.sh'
```

## 环境

| 项目 | 版本 |
|---|---|
| 本机 | macOS / Go 1.27.1（只跑原理版交叉验证） |
| 远程原生 | Ubuntu 24.04.1 LTS / Linux 6.8.0-48-generic / Go 1.24.5 |
| 远程 Docker | Docker 29.10.2 / `golang:1.24-alpine`（容器内 Go 1.24.13）/ `alpine:3.20`（3.20.10） |
| 追溯 | Git 2.43.0 |

源码指纹：`principle/main.go` sha1 `c30f88cea10c873dbbe4540f33091568023009ac`；`production/main.go` sha1 `0b3bf52aefa26eda9f571c69186428b2d3001c1c`。

## 真实输出

原理版三端逐字一致（本机 Go 1.27.1、远程 Go 1.24.5、远程 Docker Go 1.24.13）：

```text
基线 10 人日：REQ-1041=4 REQ-1042=3 REQ-1043=3 | 容量 10 人日
直接加：10+3=13，超出 3 人日 -> 拒绝
等量交换：换出 REQ-1043，换入 CR-2026-041，10-3+3=10，容量余 0 人日 -> 放行
同一条 3 人日变更的阶段代价（经典倍数量级）：
需求 3 人日 × 1 = 3 人日
设计 3 人日 × 4 = 12 人日
编码 3 人日 × 10 = 30 人日
测试 3 人日 × 35 = 105 人日
上线后 3 人日 × 100 = 300 人日
```

生产版合格单的原生与 Docker 回显逐字一致：

```text
MODE=观察
CR=CR-2026-041 通道=swap 代价=3 人日 换出=REQ-1043
必填=7/7 影响八项=8/8 分级=I 审批=产品负责人,技术负责人,架构评审,业务负责人
生效=迭代 24 第 1 周 退路=特性开关 invoice.tax_check=false
LEDGER=未写入（默认只读观察）
GATE=放行 决策已留痕，可执行等价交换并更新验收标准
RESULT=通过 exit=0
```

三条真实失败路径（原生与 Docker 逐字一致）：

```text
RESULT=拒绝 exit=3
REASON=必填缺失=[trade_off] 影响八项缺失=[downstream slo]；缺一项就不能定价

RESULT=拒绝 exit=6
REASON=紧急通道没有写明复议条件；必须留复发条件供复盘

RESULT=拒绝 exit=7
REASON=换出项 "REQ-9999" 不在基线中；答不出减哪一条就是延期
```

`-apply` 与 `-withdraw` 都只向台账追加记录，旧行保留：

```text
{"cr":"CR-2026-041","outcome":"放行"}
{"cr":"CR-2026-041","outcome":"撤销"}
```

追溯小仓库的真实回显：

```text
$ git log --oneline --grep="REQ-1042"
6322256 REQ-1042 补 6 条用例，覆盖超时与降级
f56fe43 REQ-1042 发票税号校验：接入税务校验接口

$ git log --oneline -- validate.go
f56fe43 REQ-1042 发票税号校验：接入税务校验接口
```

完整回显在 [`raw/remote-all.txt`](raw/remote-all.txt)，sha1 `0f5931e0d2c820e62d1e36f4a2023b79f19c72cd`；追溯回显在 [`raw/trace-remote.txt`](raw/trace-remote.txt)，本机原理版回显在 [`raw/local-principle.txt`](raw/local-principle.txt)。

## 假设与边界

- 三条基线需求、10 人日容量、3 人日变更与 `REQ-9999` 都是固定教学夹具，不是线上采集数据；换自己的条目即可复跑同一套账。
- 1× / 3–6× / 10× / 20–50× / 100× 是经典倍数量级，4 与 35 是区间中点；真实报价要用团队历史工时校准。
- 门禁只校验字段、账与通道；它不替产品判断优先级，也不替技术负责人判断风险。退出码 0 表示单子完整，不表示一定该做。
- 真实客户合同变更与跨法域合规审批未验证，缺合同文本、商务系统和法务确认条件。
- 远程自建目录 `/root/luban14-20261216/`、编译产物与 `--rm` 容器记录保留现场；如需清理，先列清单确认。口令未使用、未落盘，全程公钥批量模式。
