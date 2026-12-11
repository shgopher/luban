#!/usr/bin/env python3
"""用 sqlglot 把 INSERT .. SELECT 拆成列级血缘边。

为什么不是 Go：列级血缘要先有能覆盖 Hive / Spark / MySQL 方言的 SQL AST。
Go 侧现成的解析器（如 pingcap/parser）只覆盖一种方言，这里三段 SQL 混着
Hive 的 substr() 和 MySQL 的 CONCAT()，用 Python 的 sqlglot 才解析得动。

用法：
  python3 lineage_sqlglot.py ../sql/0*.sql          # 正常解析，打印边表 + 落 edges.json
  python3 lineage_sqlglot.py ../sql/bad_star.sql    # 看 SELECT * 的失败
"""
import json
import sys
from pathlib import Path

import sqlglot
from sqlglot import exp
from sqlglot.errors import SqlglotError
from sqlglot.lineage import lineage

DIALECT = "hive"


def target_table(stmt: exp.Insert) -> str:
    """INSERT INTO dwd.dwd_orders  ->  dwd.dwd_orders"""
    t = stmt.this
    if isinstance(t, exp.Schema):
        t = t.this
    parts = [p for p in (t.catalog, t.db, t.name) if p]
    return ".".join(parts)


def input_tables(stmt: exp.Insert) -> list[str]:
    """语句里出现过的物理表（去掉写入目标、CTE 名与派生表别名）。"""
    ctes = {c.alias_or_name for c in stmt.find_all(exp.CTE)}
    target = stmt.this.this if isinstance(stmt.this, exp.Schema) else stmt.this
    out = []
    for t in stmt.find_all(exp.Table):
        if t is target:
            continue
        name = ".".join([p for p in (t.catalog, t.db, t.name) if p])
        if not name or t.name in ctes:
            continue
        if name not in out:
            out.append(name)
    return out


def column_edges(sql: str, out_table: str) -> tuple[list[dict], list[str]]:
    """返回 (边列表, 解析不了的列)。"""
    stmt = sqlglot.parse_one(sql, dialect=DIALECT, error_level=sqlglot.ErrorLevel.RAISE)
    if not isinstance(stmt, exp.Insert):
        raise ValueError(f"顶层不是 INSERT，而是 {type(stmt).__name__}")

    edges, failed = [], []
    for col in stmt.expression.named_selects:
        if col == "*":
            failed.append("*")
            continue
        try:
            node = lineage(col, sql, dialect=DIALECT)
        except SqlglotError as e:
            failed.append(f"{col}: {e}")
            continue

        leaves, stack = [], [node]
        while stack:
            n = stack.pop()
            if n.downstream:
                stack.extend(n.downstream)
            elif isinstance(n.source, exp.Table):
                table = ".".join([p for p in (n.source.catalog, n.source.db, n.source.name) if p])
                leaves.append({"table": table, "field": n.name.rsplit(".", 1)[-1]})

        if not leaves:
            failed.append(f"{col}: 找不到物理来源列")
            continue
        edges.append({
            "out": f"{out_table}.{col}",
            "inputs": leaves,
            "transform": node.expression.sql(dialect=DIALECT) if node.expression is not None else "",
        })
    return edges, failed


def main(paths: list[str]) -> int:
    jobs, edge_count, problems = [], 0, []
    for p in paths:
        path = Path(p)
        sql = path.read_text(encoding="utf-8")
        try:
            stmt = sqlglot.parse_one(sql, dialect=DIALECT, error_level=sqlglot.ErrorLevel.RAISE)
            if not isinstance(stmt, exp.Insert):
                raise ValueError(f"顶层语句是 {type(stmt).__name__}，不是 INSERT")
            out_table = target_table(stmt)
            edges, failed = column_edges(sql, out_table)
            jobs.append({
                "sql": path.name,
                "job": out_table,
                "inputs": input_tables(stmt),
                "outputs": [out_table],
                "columns": edges,
                "failedColumns": failed,
            })
            edge_count += len(edges)
        except (SqlglotError, ValueError) as e:
            problems.append({"sql": path.name, "error": str(e).splitlines()[0]})
            print(f"✗ {path.name}: 解析失败 -> {str(e).splitlines()[0]}")

    for j in jobs:
        print(f"✓ {j['sql']:<22} job={j['job']:<18} 输入={len(j['inputs'])} 列级边={len(j['columns'])}")
        for c in j["columns"]:
            src = ", ".join(f"{i['table']}.{i['field']}" for i in c["inputs"])
            print(f"    {c['out']:<34} <- {src:<46} [{c['transform'][:48]}]")
        for f in j["failedColumns"]:
            print(f"    ! {j['job']}: 列 {f} 没有拆出正确血缘")

    bad_cols = sum(len(j["failedColumns"]) for j in jobs)
    doc = {"dialect": DIALECT, "jobs": jobs, "edges": edge_count, "problems": problems}
    Path("edges.json").write_text(json.dumps(doc, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"\n合计 {len(jobs)} 个任务 / {edge_count} 条列级边 / {bad_cols} 个列没拆出 / "
          f"{len(problems)} 个文件解析失败 -> edges.json")
    return 0 if not problems else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
