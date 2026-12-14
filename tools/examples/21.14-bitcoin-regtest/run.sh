#!/bin/bash
# Bitcoin Core 29.0 regtest：确认数 0→1→回滚→恢复
# 只写 DATA 指向的临时目录；不碰默认 ~/.bitcoin；脚本结束会 stop 节点。
set -euo pipefail

BIN="${BIN:-/tmp/btc29mac/bitcoin-29.0/bin}"
DATA="${DATA:-/tmp/luban214-btc-regtest}"
RPCUSER=u
RPCPASS=p
RPCPORT=18443
P2PPORT=18444
CLI="$BIN/bitcoin-cli -regtest -datadir=$DATA -rpcuser=$RPCUSER -rpcpassword=$RPCPASS -rpcport=$RPCPORT"

if [ ! -x "$BIN/bitcoind" ] || [ ! -x "$BIN/bitcoin-cli" ]; then
  echo "找不到 bitcoind / bitcoin-cli，请先把 BIN 指向 Bitcoin Core 29.0 的 bin 目录" >&2
  exit 1
fi
"$BIN/bitcoind" --version | head -1
if [ -e "$DATA" ]; then
  echo "数据目录 $DATA 已存在；为避免覆盖，请换一个 DATA 路径" >&2
  exit 1
fi
mkdir -p "$DATA"

echo "===== F1 节点未启动时查询 ====="
$CLI getblockchaininfo || true

"$BIN/bitcoind" -regtest -datadir="$DATA" -rpcuser="$RPCUSER" -rpcpassword="$RPCPASS" \
  -rpcport="$RPCPORT" -port="$P2PPORT" -txindex=1 -listen=0 \
  -fallbackfee=0.0001 -daemon

for _ in 1 2 3 4 5 6 7 8 9 10; do
  if $CLI getblockchaininfo >/dev/null 2>&1; then break; fi
  sleep 1
done

echo "===== 启动后 getblockchaininfo（截取关键字段） ====="
$CLI getblockchaininfo | python3 -c 'import json,sys; d=json.load(sys.stdin); print({k:d[k] for k in ["chain","blocks","headers","verificationprogress"]})'

echo "===== F2 错误密码 ====="
"$BIN/bitcoin-cli" -regtest -datadir="$DATA" -rpcuser="$RPCUSER" -rpcpassword=wrong \
  -rpcport="$RPCPORT" getblockchaininfo || true

echo "===== createwallet ====="
$CLI createwallet luban214
ADDR=$($CLI getnewaddress)
ADDR2=$($CLI getnewaddress)
echo "ADDR=$ADDR"
echo "ADDR2=$ADDR2"

echo "===== 生成 101 个成熟区块（截取） ====="
$CLI generatetoaddress 101 "$ADDR" > "$DATA/gen.json"
python3 -c 'import json,sys; a=json.load(open(sys.argv[1])); print("生成块数:",len(a)); print("首个块哈希:",a[0]); print("末个块哈希:",a[-1])' "$DATA/gen.json"

echo "===== getbalance ====="
$CLI getbalance

echo "===== F3 余额不足 ====="
$CLI sendtoaddress "$ADDR2" 1000 || true

TXID=$($CLI sendtoaddress "$ADDR2" 1)
echo "TXID=$TXID"
echo "===== 刚广播：confirmations=0 ====="
$CLI gettransaction "$TXID" | python3 -c 'import json,sys; d=json.load(sys.stdin); print({k:d[k] for k in ["txid","confirmations","amount"]})'

BLOCK1=$($CLI generatetoaddress 1 "$ADDR")
echo "BLOCK1=$BLOCK1"
echo "===== 1 个确认 ====="
$CLI gettransaction "$TXID" | python3 -c 'import json,sys; d=json.load(sys.stdin); print({k:d[k] for k in ["txid","confirmations","amount"]})'

HEIGHT=$($CLI getblockcount)
HASH=$($CLI getblockhash "$HEIGHT")
echo "===== 回滚：invalidateblock 第 $HEIGHT 块 ====="
$CLI invalidateblock "$HASH"
$CLI getblockcount
echo "===== 回滚后交易状态 ====="
$CLI gettransaction "$TXID" | python3 -c 'import json,sys; d=json.load(sys.stdin); print("confirmations=", d["confirmations"])'

echo "===== 恢复：reconsiderblock 第 $HEIGHT 块 ====="
$CLI reconsiderblock "$HASH"
$CLI getblockcount
echo "===== 恢复后确认数 ====="
$CLI gettransaction "$TXID" | python3 -c 'import json,sys; d=json.load(sys.stdin); print("confirmations=", d["confirmations"])'

$CLI stop
