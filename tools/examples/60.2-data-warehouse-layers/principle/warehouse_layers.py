#!/usr/bin/env python3
"""60.2 原理版：SQLite 四层数仓 ODS -> DWD -> DWS -> ADS（只用标准库）。"""
import hashlib
import sqlite3

# 同一批订单被投递了两次，o2 金额被修正；第三批是迟到的退款
BATCH1 = [
    ("o1", "u1", 10000, "paid",     "2026-10-01T10:00:00", "2026-10-01"),
    ("o2", "u2", 20000, "paid",     "2026-10-01T11:00:00", "2026-10-01"),
    ("o3", "u1",  5000, "canceled", "2026-10-02T09:00:00", "2026-10-02"),
    ("o4", "u3", 30000, "paid",     "2026-10-02T12:00:00", "2026-10-02"),
    ("o5", "u2", 15000, "paid",     "2026-10-03T08:00:00", "2026-10-03"),
    ("o6", "u1", 12000, "paid",     "2026-10-03T15:00:00", "2026-10-03"),
    ("o7", "u3",  8000, "paid",     "2026-10-03T18:00:00", "2026-10-03"),
    ("o8", "u2",  9000, "created",  "2026-10-04T07:00:00", "2026-10-04"),
]
BATCH2 = [(o, u, (21000 if o == "o2" else a), s,
           ("2026-10-05T01:04:00" if o == "o2" else t), d)
          for o, u, a, s, t, d in BATCH1]
BATCH3 = [
    ("o2", "u2", 21000, "refunded", "2026-10-06T01:58:00", "2026-10-01"),
    ("o5", "u2", 15000, "refunded", "2026-10-06T01:59:00", "2026-10-03"),
    ("o9", "u3",  6000, "paid",     "2026-10-04T20:00:00", "2026-10-04"),
]

DDL = """
CREATE TABLE ods_orders (            -- 贴源：不设主键、不更新、只追加
  order_id TEXT, user_id TEXT, amount_cents INTEGER, status TEXT,
  updated_at TEXT, dt TEXT, batch_id TEXT
);
CREATE TABLE dwd_trade_order_di (    -- 明细：一单一行，保留最新状态
  order_id TEXT PRIMARY KEY, user_id TEXT, amount_cents INTEGER,
  status TEXT, updated_at TEXT, dt TEXT
);
CREATE TABLE dws_trade_sales_1d (    -- 轻度汇总：按订单日期
  dt TEXT PRIMARY KEY, paid_orders INTEGER, gmv_cents INTEGER,
  refund_cents INTEGER, net_cents INTEGER
);
CREATE TABLE ads_trade_gmv_1d (      -- 应用层：只给看板/接口用
  dt TEXT PRIMARY KEY, gmv_yuan REAL, net_yuan REAL, refund_rate REAL
);
"""

def ingest(con, rows, batch_id):
    con.executemany(
        "INSERT INTO ods_orders VALUES (?,?,?,?,?,?,?)",
        [(*r, batch_id) for r in rows],
    )

def build_dwd(con):
    """幂等合并：同一 order_id 只留 updated_at 最大的一行。"""
    con.executescript("""
    WITH latest AS (
      SELECT *, ROW_NUMBER() OVER (
               PARTITION BY order_id ORDER BY updated_at DESC, batch_id DESC
             ) AS rn
      FROM ods_orders
    )
    INSERT INTO dwd_trade_order_di
    SELECT order_id, user_id, amount_cents, status, updated_at, dt
    FROM latest WHERE rn = 1
    ON CONFLICT(order_id) DO UPDATE SET
      amount_cents = excluded.amount_cents,
      status       = excluded.status,
      updated_at   = excluded.updated_at,
      dt           = excluded.dt
    WHERE excluded.updated_at > dwd_trade_order_di.updated_at;
    """)

def build_marts(con, dts):
    """按分区重建：先删后插 + 事务，重跑结果不变。"""
    con.execute("BEGIN")
    for dt in dts:
        con.execute("DELETE FROM dws_trade_sales_1d WHERE dt = ?", (dt,))
        con.execute("""
        INSERT INTO dws_trade_sales_1d
        SELECT dt,
               SUM(CASE WHEN status = 'paid' THEN 1 ELSE 0 END),
               SUM(CASE WHEN status IN ('paid','refunded') THEN amount_cents ELSE 0 END),
               SUM(CASE WHEN status = 'refunded' THEN amount_cents ELSE 0 END),
               SUM(CASE WHEN status IN ('paid','refunded') THEN amount_cents ELSE 0 END)
                 - SUM(CASE WHEN status = 'refunded' THEN amount_cents ELSE 0 END)
        FROM dwd_trade_order_di
        WHERE dt = ? AND status IN ('paid','refunded') GROUP BY dt
        """, (dt,))
        con.execute("DELETE FROM ads_trade_gmv_1d WHERE dt = ?", (dt,))
        con.execute("""
        INSERT INTO ads_trade_gmv_1d
        SELECT dt, gmv_cents / 100.0, net_cents / 100.0,
               CASE WHEN gmv_cents = 0 THEN 0
                    ELSE ROUND(refund_cents * 1.0 / gmv_cents, 4) END
        FROM dws_trade_sales_1d WHERE dt = ?
        """, (dt,))
    con.commit()

def checksum(con, table, cols):
    rows = con.execute(f"SELECT {cols} FROM {table} ORDER BY 1").fetchall()
    return hashlib.sha256(repr(rows).encode()).hexdigest()[:12]

def main():
    con = sqlite3.connect(":memory:")
    con.executescript(DDL)
    ingest(con, BATCH1, "2026-10-05T01:00")
    ingest(con, BATCH2, "2026-10-05T01:05")
    print("ODS 原始行数：", con.execute("SELECT COUNT(*) FROM ods_orders").fetchone()[0],
          "（两批投递，其中 8 行是重复）")

    print("\n① 报表直接查 ODS（错误示范）")
    print("  rows_cnt | gmv_yuan")
    for row in con.execute("""SELECT COUNT(*), ROUND(SUM(amount_cents)/100.0,2)
                              FROM ods_orders WHERE status='paid'"""):
        print("  " + " | ".join(map(str, row)))

    build_dwd(con)
    build_marts(con, ["2026-10-01", "2026-10-02", "2026-10-03", "2026-10-04"])
    print("\n② DWD 明细（一单一行）")
    for row in con.execute("""SELECT order_id, amount_cents/100.0, status, dt
                              FROM dwd_trade_order_di ORDER BY order_id"""):
        print("  " + " | ".join(map(str, row)))
    print("\n③ DWS 日汇总")
    for row in con.execute("""SELECT dt, paid_orders, gmv_cents/100.0, refund_cents/100.0,
                                     net_cents/100.0 FROM dws_trade_sales_1d ORDER BY dt"""):
        print("  " + " | ".join(map(str, row)))
    print("\n④ ADS 应用层")
    for row in con.execute("""SELECT dt, gmv_yuan, net_yuan, refund_rate
                              FROM ads_trade_gmv_1d ORDER BY dt"""):
        print("  " + " | ".join(map(str, row)))

    h1 = (checksum(con, "dws_trade_sales_1d", "*"), checksum(con, "ads_trade_gmv_1d", "*"))
    build_dwd(con)
    build_marts(con, ["2026-10-01", "2026-10-02", "2026-10-03", "2026-10-04"])
    h2 = (checksum(con, "dws_trade_sales_1d", "*"), checksum(con, "ads_trade_gmv_1d", "*"))
    print(f"\n⑤ 幂等重跑：{h1[0]}/{h1[1]} vs {h2[0]}/{h2[1]} -> "
          f"{'一致' if h1 == h2 else '不一致'}")

    ingest(con, BATCH3, "2026-10-06T02:00")
    build_dwd(con)
    build_marts(con, ["2026-10-01", "2026-10-03", "2026-10-04"])
    print("\n⑥ 迟到退款后（只重算 10-01 / 10-03 / 10-04）")
    for row in con.execute("""SELECT dt, gmv_yuan, net_yuan, refund_rate
                              FROM ads_trade_gmv_1d ORDER BY dt"""):
        print("  " + " | ".join(map(str, row)))

    direct = con.execute("SELECT SUM(amount_cents)/100.0 FROM ods_orders WHERE status='paid'").fetchone()[0]
    gross = con.execute("SELECT SUM(gmv_yuan) FROM ads_trade_gmv_1d").fetchone()[0]
    net = con.execute("SELECT SUM(net_yuan) FROM ads_trade_gmv_1d").fetchone()[0]
    print(f"\n最终对账：ODS 直查 {direct:.2f} 元；ADS 毛 {gross:.2f} 元 / 净 {net:.2f} 元；"
          f"直查多算 {(direct-gross)/gross*100:.1f}%")

main()
