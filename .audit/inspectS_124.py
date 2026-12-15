#!/usr/bin/env python3
import importlib.util, sys
from pathlib import Path
SK = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
spec = importlib.util.spec_from_file_location("frg", SK)
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)
text = Path("/Users/shgopher/Desktop/family/luban/v2/L0-运行时底座/12-集群资源调度/12.4-共享状态调度.md").read_text()
by_idx = {b.idx: b for b in frg.parse_blocks(text)}
for lo, hi in [(4,4),(117,118),(2,10),(36,38),(40,42),(24,26)]:
    print(f"=== P{lo}-P{hi} ===")
    for i in range(lo, hi+1):
        b = by_idx.get(i)
        if b:
            print(f"P{i} {b.kind}: {b.raw.strip().replace(chr(10),' ')[:180]}")
