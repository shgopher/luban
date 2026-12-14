# 21.14 生产版：Bitcoin Core 29.0 regtest 里的确认数

对应正文：[21.14 PoW 与中本聪共识](../../../v2/L1-分布式原理/21-共识与选主/21.14-PoW与中本聪共识.md)

## 这段代码证明什么

| 实验 | 真实回显 | 正文对应 |
|---|---|---|
| 建钱包 + 挖 101 块 | `blocks: 0 → 101`，余额 `50.00000000` | 「生产版」 |
| 转账确认 | 同一笔 txid `confirmations: 0 → 1` | 「生产版」 |
| 回滚 / 恢复 | `invalidateblock` 后高度 `102 → 101`、确认 `1 → 0`；`reconsiderblock` 后恢复 | 「概率最终性」 |
| 三条失败路径 | 节点未启动 / 错误密码 / 余额不足，原样报错 | 「生产版」 |

## 版本与准备

本机实测：Bitcoin Core **v29.0.0**，`bitcoind --version` 输出 `Bitcoin Core daemon version v29.0.0`；二进制来自 bitcoincore.org 的 `bitcoin-29.0-arm64-apple-darwin.tar.gz`（Linux x86_64 可换 `bitcoin-29.0-x86_64-linux-gnu.tar.gz`）。**regtest 是本地测试链，币没有真实价值，块由 RPC 手工挖出；它验证的是节点代码里的确认/重组行为，不是 10 分钟出块节奏。**

```bash
# 下载并解压到临时目录（示例路径，按你的系统改）
curl -sSLO https://bitcoincore.org/bin/bitcoin-core-29.0/bitcoin-29.0-arm64-apple-darwin.tar.gz
tar -xzf bitcoin-29.0-arm64-apple-darwin.tar.gz -C /tmp
BIN=/tmp/bitcoin-29.0/bin /tmp/bitcoin-29.0/bin/bitcoind --version | head -1

# 一键跑完整流程（脚本只创建新 DATA 目录，不碰默认 ~/.bitcoin）
BIN=/tmp/bitcoin-29.0/bin DATA=/tmp/luban214-btc-regtest bash run.sh
```

脚本结束会执行 `$CLI stop`。不会自动删除数据目录；要重跑，请换一个 `DATA` 路径，别直接覆盖旧目录。

## 真实回显（截取，完整版见 raw.txt）

```text
===== F1 节点未启动时查询 =====
error: timeout on transient error: Could not connect to the server 127.0.0.1:18443
...
Bitcoin Core starting
===== 启动后 getblockchaininfo（截取关键字段） =====
{'chain': 'regtest', 'blocks': 0, 'headers': 0, 'verificationprogress': 1}
===== F2 错误密码 =====
error: Authorization failed: Incorrect rpcuser or rpcpassword
===== createwallet =====
{
  "name": "luban214"
}
===== 生成 101 个成熟区块（截取） =====
生成块数: 101
首个块哈希: 4cfb4449dda00106ce26c769672a5a18158cb0846b99cd786e2c8f2f2ddc5679
===== getbalance =====
50.00000000
===== F3 余额不足 =====
error code: -6
error message:
Insufficient funds
TXID=590d10732a91e54868d87d173e70f24d96a6d99727bb3974deeb7da0490f37e8
===== 刚广播：confirmations=0 =====
{'txid': '590d10732a91e54868d87d173e70f24d96a6d99727bb3974deeb7da0490f37e8', 'confirmations': 0, 'amount': 0.0}
===== 1 个确认 =====
{'txid': '590d10732a91e54868d87d173e70f24d96a6d99727bb3974deeb7da0490f37e8', 'confirmations': 1, 'amount': 0.0}
===== 回滚：invalidateblock 第 102 块 =====
101
===== 回滚后交易状态 =====
{'txid': '590d10732a91e54868d87d173e70f24d96a6d99727bb3974deeb7da0490f37e8', 'confirmations': 0, 'amount': 0.0}
===== 恢复：reconsiderblock 第 102 块 =====
102
===== 恢复后确认数 =====
{'txid': '590d10732a91e54868d87d173e70f24d96a6d99727bb3974deeb7da0490f37e8', 'confirmations': 1, 'amount': 0.0}
Bitcoin Core stopping
```

地址与 txid 是这次运行的样本，每次都不同。`amount: 0.0` 是因为收付款地址都在同一个钱包里，净额相抵；判断写没写进链，要看 `confirmations`。`invalidateblock` / `reconsiderblock` 只改本地节点视图，用来演示「1 个确认可以收回」，不是主网攻击。

## 参数为什么这么写

| 参数 | 作用 |
|---|---|
| `-regtest` | 本地测试链，块即时挖出，币无价值 |
| `-datadir` | 独立数据目录，不碰默认钱包 |
| `-rpcuser/-rpcpassword/-rpcport` | CLI 登录用；生产环境请换 cookie / `rpcauth`，别用明文口令 |
| `-txindex=1` | 允许按 txid 查任意历史交易 |
| `-listen=0` | 单机实验不开 P2P 监听 |
| `-fallbackfee=0.0001` | regtest 手续费兜底，否则广播时报 `Fee estimation failed` |

## 边界

- 不模拟挖矿竞争：块由 `generatetoaddress` 直接产出，因此不能从这里读「平均 10 分钟」。
- 不模拟 Sybil 与 51% 攻击：这里只演示确认数与本地重组；攻击概率在 `21.14-pow/` 的模拟里。
- 官方二进制的哈希与签名校验请在下载当天按 bitcoincore.org 页面给出的 SHA256SUMS 执行；本文只固定版本号与下载文件路径。
