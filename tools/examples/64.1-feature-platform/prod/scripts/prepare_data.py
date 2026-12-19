"""生成离线特征表（Parquet）：event_timestamp 是业务发生时间，created_timestamp 是产出/可用时间。

用法：
  python prepare_data.py            # 全量数据（含第 130、150 天的后续变化）
  python prepare_data.py --bad-u4   # 模拟上游坏批次：u4 被错误地降级成 basic（第 140 天产出）
"""
import argparse
from pathlib import Path

import pandas as pd

BASE = pd.Timestamp("2026-07-20", tz="UTC")

ROWS = [
    ("u1", "basic", 1, 10, 10),
    ("u1", "gold", 3, 90, 105),     # 事件在第 90 天，第 105 天才产出：label_time=day100 不能用
    ("u2", "silver", 2, 20, 20),
    ("u2", "platinum", 4, 90, 90),
    ("u3", "basic", 1, 130, 130),
    ("u4", "gold", 3, 80, 80),
    ("u5", "basic", 1, 5, 5),
    ("u5", "gold", 3, 50, 50),
    ("u5", "platinum", 4, 150, 150),
]


def build(path: str, bad_u4: bool = False) -> pd.DataFrame:
    rows = list(ROWS)
    if bad_u4:
        rows.append(("u4", "basic", 1, 140, 140))  # 坏批次：更晚的事件时间，会覆盖在线值
    df = pd.DataFrame(rows, columns=["user_id", "level", "level_rank", "event_day", "avail_day"])
    df["event_timestamp"] = BASE + pd.to_timedelta(df["event_day"], unit="D")
    df["created_timestamp"] = BASE + pd.to_timedelta(df["avail_day"], unit="D")
    df = df[["user_id", "level", "level_rank", "event_timestamp", "created_timestamp"]]
    Path(path).parent.mkdir(parents=True, exist_ok=True)
    df.to_parquet(path, index=False)
    return df


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--bad-u4", action="store_true")
    args = ap.parse_args()
    out = build("data/user_level.parquet", bad_u4=args.bad_u4)
    print(f"写入 data/user_level.parquet，共 {len(out)} 行，bad_u4={args.bad_u4}")
    print(out.to_string(index=False))