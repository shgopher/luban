#!/usr/bin/env python3
"""46.1 数据建模：分析引擎侧的 SCD-2 与 MERGE INTO（DuckDB 2.0.1 实测）。

MySQL 没有 MERGE 语句，数仓侧（Hive / Spark / DuckDB）才有。
本脚本用同一份业务数据跑一遍，重点看两件事：

1. 标准 MERGE INTO 怎么写 SCD-2 的“新增版本 + 关闭旧版本”；
2. 只做 MERGE、不关旧版本，迟到变更会造成什么（区间重叠）。

跑法（在 tools/examples/46.1-datamodel/duckdb 下）：
    PYTHONPATH=<repo>/.cache/pylibs python3 scd2_merge.py
"""

import duckdb

DB = "scd2.duckdb"

BATCH_A = [
    ("P-100", "旗舰手机", "手机", "2023-01-01", "BATCH-A"),
    ("P-200", "充电器", "配件", "2023-01-01", "BATCH-A"),
    ("P-300", "蓝牙音箱", "影音", "2023-01-01", "BATCH-A"),
]
BATCH_B = [("P-100", "旗舰手机", "智能设备", "2024-06-01", "BATCH-B")]
BATCH_D = [("P-300", "蓝牙音箱", "智能影音", "2024-10-01", "BATCH-D")]
BATCH_C_LATE = [("P-200", "充电器", "智能配件", "2024-04-01", "BATCH-C")]  # 迟到 4 个月

CHAIN_SQL = """
WITH chain AS (
  SELECT product_id, name, category, effective_date,
         LEAD(effective_date) OVER (PARTITION BY product_id ORDER BY effective_date) AS next_effective
  FROM stg_product_change
)
SELECT
  -- 代理键：业务键 + 生效日的哈希，重算不变，事实表引用不会失效
  ('x' || substr(md5(product_id || '#' || effective_date), 1, 15))::bit(60)::bigint AS product_key,
  product_id, name, category,
  effective_date AS valid_from,
  COALESCE(next_effective - INTERVAL 1 DAY, DATE '9999-12-31') AS valid_to,
  CASE WHEN next_effective IS NULL THEN 1 ELSE 0 END AS is_current,
  row_number() OVER (PARTITION BY product_id ORDER BY effective_date) AS version
FROM chain
"""


def show(con, title, sql):
    print(f"\n=== {title} ===")
    rows = con.execute(sql).fetchall()
    cols = [d[0] for d in con.description]
    print(" | ".join(cols))
    for r in rows:
        print(" | ".join("" if v is None else str(v) for v in r))


def main():
    con = duckdb.connect(DB)
    con.execute("DROP TABLE IF EXISTS stg_product_change")
    con.execute("DROP TABLE IF EXISTS dim_product")
    con.execute("""
        CREATE TABLE stg_product_change (
          product_id VARCHAR, name VARCHAR, category VARCHAR,
          effective_date DATE, batch_id VARCHAR,
          PRIMARY KEY (product_id, effective_date))
    """)
    con.execute("""
        CREATE TABLE dim_product (
          product_key BIGINT PRIMARY KEY, product_id VARCHAR, name VARCHAR,
          category VARCHAR, valid_from DATE, valid_to DATE,
          is_current TINYINT, version INTEGER)
    """)

    def stage(rows):
        con.executemany(
            "INSERT INTO stg_product_change VALUES (?,?,?,?,?) "
            "ON CONFLICT (product_id, effective_date) DO UPDATE "
            "SET name = excluded.name, category = excluded.category, batch_id = excluded.batch_id",
            rows,
        )

    stage(BATCH_A)
    stage(BATCH_B)
    stage(BATCH_D)
    stage(BATCH_C_LATE)

    # 标准 MERGE INTO：整条版本链一次比对，匹配则更新生效区间，不匹配则插入。
    # 幂等：同一份日志重跑，UPDATE 写回同样的值，INSERT 无行可插。
    merge_sql = f"""
    MERGE INTO dim_product AS d
    USING ({CHAIN_SQL}) AS s
    ON d.product_key = s.product_key
    WHEN MATCHED THEN UPDATE SET
      valid_to = s.valid_to, is_current = s.is_current, category = s.category, version = s.version
    WHEN NOT MATCHED THEN INSERT
      (product_key, product_id, name, category, valid_from, valid_to, is_current, version)
      VALUES (s.product_key, s.product_id, s.name, s.category, s.valid_from, s.valid_to, s.is_current, s.version)
    """
    con.execute(merge_sql)
    show(con, "MERGE 后的版本链", """
        SELECT product_id, category, valid_from, valid_to, is_current, version
        FROM dim_product ORDER BY product_id, valid_from
    """)

    n = con.execute("SELECT COUNT(*) FROM dim_product").fetchone()[0]
    print(f"\n版本行数 = {n}")

    # 重跑一次，验证 MERGE 的幂等性
    con.execute(merge_sql)
    n2 = con.execute("SELECT COUNT(*) FROM dim_product").fetchone()[0]
    print(f"重跑一次后版本行数 = {n2}（应与上一行相同）")

    # 坑 1：只插新版本、不关旧版本 —— P-300 出现两条“当前版本”
    con.execute("""
        INSERT INTO dim_product VALUES
          (('x' || substr(md5('P-300#2024-12-05'), 1, 15))::bit(60)::bigint,
           'P-300', '蓝牙音箱', '智能家居', DATE '2024-12-05', DATE '9999-12-31', 1, 3)
        ON CONFLICT (product_key) DO NOTHING
    """)
    show(con, "坑 1：只插新版本、没关旧版本，P-300 有两条 9999 尾", """
        SELECT product_id, category, valid_from, valid_to, is_current
        FROM dim_product WHERE product_id = 'P-300' ORDER BY valid_from
    """)

    # 坑 2：MERGE 只能“改已存在的键、插新键”，删不掉上游日志里没有的脏版本。
    # 补一条 2024-12-01 的变更再 MERGE，脏行（2024-12-05）依然在，与新区间重叠。
    stage([("P-300", "蓝牙音箱", "智能家居", "2024-12-01", "BATCH-E")])
    con.execute(merge_sql)
    show(con, "坑 2：再 MERGE 一次，脏行删不掉、与新区间重叠", """
        SELECT product_id, category, valid_from, valid_to, is_current
        FROM dim_product WHERE product_id = 'P-300' ORDER BY valid_from
    """)
    show(con, "重叠对数（应为 0）", """
        SELECT COUNT(*) AS overlap_pairs FROM dim_product a JOIN dim_product b
          ON a.product_id = b.product_id AND a.product_key < b.product_key
         AND a.valid_from <= b.valid_to AND b.valid_from <= a.valid_to
    """)

    # 结论：MERGE 适合增量；要保证“整链一致”，必须整表重建（或加 DELETE 子句，按水位清脏行）。
    con.execute("DELETE FROM dim_product")
    con.execute(f"INSERT INTO dim_product {CHAIN_SQL}")
    show(con, "整表重建后：重叠 0、每个业务键恰好一个当前版本", """
        SELECT (SELECT COUNT(*) FROM dim_product a JOIN dim_product b
                  ON a.product_id = b.product_id AND a.product_key < b.product_key
                 AND a.valid_from <= b.valid_to AND b.valid_from <= a.valid_to) AS overlap_pairs,
               (SELECT COUNT(*) FROM dim_product WHERE is_current = 1) AS current_rows,
               (SELECT COUNT(DISTINCT product_id) FROM dim_product) AS products
    """)


if __name__ == "__main__":
    main()
