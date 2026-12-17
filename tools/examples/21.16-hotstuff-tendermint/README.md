# 21.16 HotStuff 与 Tendermint · 示例区

对应正文：[21.16 HotStuff 与 Tendermint](../../../v2/L1-分布式原理/21-共识与选主/21.16-HotStuff与Tendermint.md)。

## 原理版

纯 Go 标准库、不联网，教学模型（不是可上线实现）：

```bash
cd principle
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go   # 输出见 ../raw-principle-local.txt
```

四段输出：PBFT 与 HotStuff 换主消息数对比（N=4/16/64）；HotStuff QC 链与三链提交（view=3 提交 B1，view=4 线性换主 O(N)=3 条）；Tendermint 轮次与锁定（round=1 冲突块只有 1/4 票，round=2 改提 B1 拿到 3/4）；2/4 在线时活跃性停摆。

## 生产版

仅验证 Tendermint 路线的真实组件 **CometBFT v0.38.26**；HotStuff 没有对应 Go 单机二进制，未做生产验证。

前置：Go（本机 1.27.1 / darwin/arm64）与 `curl`、`python3`；`run.sh` 会在 `/tmp/luban-bin-2116` 安装 cometbft，在 `/tmp/luban2116-run` 生成四节点测试网，结束时清理：

```bash
cd production
bash run.sh   # 输出见 ../raw-production-local.txt
```

真实回显要点：4/4 出块（height 0→2）；停 node3 后 3/4 继续（2→3）；再停 node2 后 2/4 停摆（3→3）；恢复 node2/node3 后继续（3→4）；失败路径：同 home 重复启动因数据库锁失败（`resource temporarily unavailable`）；清理阶段杀掉全部节点并删除临时目录。

块高具体数字随启动调度浮动，方向（4/4 增长、3/4 增长、2/4 停住、恢复后增长）是判据。
