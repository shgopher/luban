import re, json
from pathlib import Path
ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / ".audit/70.1-内容生产与审核-首读-2026-12-19.md"
D = json.loads((ROOT / ".audit/70.1-answers-data.json").read_text())
A = {"R0": "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"}
for i, b in enumerate(D["B"], 1):
    if i <= 32:
        A[f"B{i}"] = b
A.update(D["T"]); A.update(D["S"]); A.update(D["C"]); A["V"] = D["V"]
text = ART.read_text(encoding="utf-8")
out, cur = [], None
for line in text.splitlines():
    m = re.match(r"^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]", line)
    if m: cur = m.group(1)
    am = re.match(r"^(\s*)▸\s*(答|朗读|读毕|判定)[:：].*$", line)
    if am and cur in A:
        line = f"{am.group(1)}▸ {am.group(2)}：{A[cur]}"
    out.append(line)
ART.write_text("\n".join(out) + "\n", encoding="utf-8")
print("filled", len(A))
