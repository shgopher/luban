import importlib.util
import sys
from pathlib import Path

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
m = importlib.util.module_from_spec(spec)
sys.modules["frg"] = m
spec.loader.exec_module(m)

text = Path("/Users/shgopher/Desktop/family/luban/v2/L5-工程效能/55-发布与回滚/55.1-发布策略.md").read_text(encoding="utf-8")
for b in m.parse_blocks(text):
    if b.is_readable:
        print(f"P{b.idx:3d} L{b.start:3d}-{b.end:3d} {b.kind:7s} {b.brief(60)}")
