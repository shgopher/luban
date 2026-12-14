import importlib.util
import sys
from pathlib import Path

MOD = Path.home() / ".workbuddy/skills/luban-writing/scripts/first-read-gate.py"
spec = importlib.util.spec_from_file_location("frg", MOD)
m = importlib.util.module_from_spec(spec)
sys.modules["frg"] = m
spec.loader.exec_module(m)
p = Path("/Users/shgopher/Desktop/family/luban/v2/L2-架构风格/28-面向服务与集成/28.5-遗留系统集成.md")
for b in m.parse_blocks(p.read_text()):
    first = b.raw.strip().splitlines()[0][:70] if b.raw.strip() else ""
    print(f"P{b.idx:3} L{b.start:3}-{b.end:3} {b.kind:7} readable={int(b.is_readable)} | {first}")
