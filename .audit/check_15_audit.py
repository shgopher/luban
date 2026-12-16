"""Independent cross-check of the 1.5 first-read audit: citations and sample quotes."""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SPEC = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(SPEC)
sys.modules["frg"] = frg
SPEC.loader.exec_module(frg)

src, questions, answers, fields = frg.parse_audit(
    ROOT / ".audit/1.5-需求到技术的翻译-首读-终稿-2026-12-16.md"
)
text = (ROOT / "v2/需求/1-需求工程/1.5-需求到技术的翻译.md").read_text(encoding="utf-8")
assert frg.sha1_text(text) == src, "source sha mismatch"
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
errs = []
n_cite = n_quote = 0

for qid, ans in answers.items():
    if not qid.startswith("T") or qid.startswith("T+"):
        continue
    # each Lxx citation that is followed by a 「quote」 must contain that quote
    for m in re.finditer(r"L(\d{1,5})\s*(?:写了|的|里|写了「)?\s*「([^」]{4,80})」", ans):
        lno, quote = int(m.group(1)), m.group(2)
        n_cite += 1
        n_quote += 1
        if lno > len(lines):
            errs.append(f"{qid}: L{lno} out of range")
        elif frg._norm(quote) not in frg._norm(lines[lno - 1]):
            errs.append(f"{qid}: L{lno} does not contain 「{quote}」 -> {lines[lno-1][:90]}")

# T+ answers: only check line bounds
for qid in ("T+1", "T+2", "T+3"):
    for lno in re.findall(r"L(\d{1,5})", answers[qid]):
        if int(lno) > len(lines):
            errs.append(f"{qid}: L{lno} out of range")

# S answers: the quoted first sentence must be in the specified window
for qid, ans in answers.items():
    if not qid.startswith("S"):
        continue
    q = questions.get(qid, "")
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    if not m:
        continue
    win = range(int(m.group(1)), int(m.group(2) or m.group(1)) + 1)
    quote = frg.quoted_first_sentence(ans)
    if not quote or not any(frg.prefix_match(quote, by_idx[i].raw) for i in win if i in by_idx):
        errs.append(f"{qid}: quote {quote!r} not in window {list(win)}")

empty = [q for q, a in answers.items() if q != "V" and frg.is_empty_answer(a)]
if empty:
    errs.append(f"empty answers: {empty}")
print(f"checked {n_cite} line citations / {n_quote} quotes / {len(answers)} answers")
print("\n".join(errs) if errs else "INDEPENDENT_CHECK_OK")
sys.exit(1 if errs else 0)
