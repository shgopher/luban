#!/usr/bin/env python3
"""把 cometbft testnet 生成的 4 个节点改成同一台机器上不同端口。"""
import json, re, sys
from pathlib import Path

root = Path(sys.argv[1])
base = int(sys.argv[2]) if len(sys.argv) > 2 else 36650
nodes = sorted([p for p in root.iterdir() if p.is_dir() and p.name.startswith('node')])
ids = []
for i, nd in enumerate(nodes):
    g = json.loads((nd / 'config' / 'genesis.json').read_text())
    # node key 的 ID 在每个节点 config 的 persistent_peers 里，按生成顺序取
    txt = (nd / 'config' / 'config.toml').read_text()
    m = re.search(r'persistent_peers = "([^"]+)"', txt)
    peers = m.group(1).split(',') if m else []
    ids = [x.split('@')[0] for x in peers]
    break
peers_new = ','.join(f'{nid}@127.0.0.1:{base + i*10}' for i, nid in enumerate(ids))
for i, nd in enumerate(nodes):
    cfg = nd / 'config' / 'config.toml'
    txt = cfg.read_text()
    txt = re.sub(r'proxy_app = "tcp://127\.0\.0\.1:\d+"', f'proxy_app = "tcp://127.0.0.1:{base + 8 + i*10}"', txt)
    # [rpc] laddr 第一处 tcp://127.0.0.1:26657
    txt = re.sub(r'laddr = "tcp://127\.0\.0\.1:26657"', f'laddr = "tcp://127.0.0.1:{base + 7 + i*10}"', txt)
    # [p2p] laddr
    txt = re.sub(r'laddr = "tcp://0\.0\.0\.0:\d+"', f'laddr = "tcp://127.0.0.1:{base + i*10}"', txt)
    txt = re.sub(r'persistent_peers = "[^"]+"', f'persistent_peers = "{peers_new}"', txt)
    txt = re.sub(r'timeout_commit = "[^"]+"', 'timeout_commit = "300ms"', txt)
    txt = re.sub(r'timeout_propose = "[^"]+"', 'timeout_propose = "500ms"', txt)
    txt = re.sub(r'timeout_prevote = "[^"]+"', 'timeout_prevote = "200ms"', txt)
    txt = re.sub(r'timeout_precommit = "[^"]+"', 'timeout_precommit = "200ms"', txt)
    cfg.write_text(txt)
    print(f'{nd.name}: rpc={base+7+i*10} p2p={base+i*10} proxy={base+8+i*10}')
print('persistent_peers:', peers_new)
