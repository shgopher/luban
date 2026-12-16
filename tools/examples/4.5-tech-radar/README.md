# 4.5 技术雷达与新技术跟踪：可运行示例

对应节：[4.5 技术雷达与新技术跟踪](../../v2/需求/4-技术决策与ROI/4.5-技术雷达与新技术跟踪.md)

两层演示：

- **原理版** `principle/main.go`：把「证据等级 + 适用前提 + 退出条件 + 人工结论」折成环位。固定 5 个条目，纯标准库，`go run` 即跑。回答「雷达判定怎么动」。
- **生产版** `production/main.go` + `production/radar/*.yaml`：一个真正的 CI 门禁，读目录里的雷达条目，逐条查三件套与证据封顶，再查 Trial 并行数，违规就 `exit 1`。回答「怎么上线、怎么拦人、怎么退」。

## 跑法

```bash
# 原理版
cd principle && GO111MODULE=off go run main.go

# 生产版：三种夹具
cd production
GO111MODULE=off go run main.go radar/bad      # 2 处违规 + 证据封顶冲突 -> exit 1
GO111MODULE=off go run main.go radar/good     # 全部合规 -> exit 0
GO111MODULE=off go run main.go radar/overcap  # Trial=4 超上限 -> exit 1
```

远程复跑（用户指定优先远程 + 远程 Docker；因远程 1 核、容器内直接编译易 OOM，采用「远程原生编译静态二进制 → 远程 alpine:3.20 容器挂载执行」，仍属远程 Docker 真跑）：

```bash
scp -r principle production root@189.24.91.75:/root/luban45-20261216/
ssh root@189.24.91.75 'bash /root/luban45-20261216/run.sh'
```

## 真实输出

确定性输出已落 `raw/`：

| 文件 | 内容 |
|---|---|
| `raw/env.txt` | 三端环境说明（本机 go1.27.1 / 远程 Ubuntu24.04.1 go1.24.5 / 远程 alpine:3.20） |
| `raw/local-principle.txt` | 本机原理版输出 |
| `raw/remote-native-and-docker.txt` | 远程原生编译 + 远程 Docker 全量回显（含 env / 原理版 native+docker / 门禁 bad/good/overcap 各 native+docker） |
| `raw/local-gate-{bad,good,overcap}.txt` | 本机门禁三种夹具输出 |

三端一致性：原理版 7 行输出在本机 go1.27.1、远程原生 go1.24.5、远程 `alpine:3.20` 容器三端逐字一致；门禁 three fixtures 的 `结论 REJECT/PASS` 与违规项在三端一致，退出码 bad=1 / good=0 / overcap=1。

## 数字口径与浮动说明

- 原理版「合计 Adopt=1 Trial=0 Assess=3 Hold=1」是 5 个固定条目按 `ringOf` 规则算出的整数账，输入写死在 `main.go`，三端可复跑，不浮动。
- 「容量闸门 Trial<=3」是规则常量，与书稿「Trial 并行数 ≤ 3」一致；示例只有 5 条，20–40 条的总量区间不在演示范围，正文已注明。
- `good` 夹具里 gRPC 条目写 L2（自家灰度 4 周），`bad` 夹具里向量库条目写 L0 却标 Adopt —— 这是门禁要抓的两类错，不是真实项目结论。
- 门禁用标准库手解析固定 `key: value` 结构，不拉第三方 YAML 包；换真实项目时应接 `gopkg.in/yaml.v3` 并补 schema 校验。
- 真实云厂商条目、社区 issue 响应时间、召回率阈值均需自家数据，示例用占位值，正文标注「未验证 + 缺什么条件」。

## 清理

远程只建了 `/root/luban45-20261216/` 目录、两个自建静态二进制与 `--rm` 的 `alpine:3.20` 容器；未删远程任何既有内容。需要清理时先列清单、经确认后再删该自建目录。
