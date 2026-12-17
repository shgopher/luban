#!/usr/bin/env python3
"""数据质量门禁：用 Great Expectations 0.18.12 校验订单数据，按 mode 决定是否阻断。"""
import argparse
import hashlib
import json
import os
import shutil
import sys

import great_expectations as gx


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    return h.hexdigest()


def run_checkpoint(csv_path):
    context = gx.get_context(mode="ephemeral")
    ds = context.sources.add_pandas("orders_ds")
    asset = ds.add_csv_asset("orders_asset", filepath_or_buffer=csv_path)
    batch_request = asset.build_batch_request()
    context.add_expectation_suite("orders_suite")
    validator = context.get_validator(
        batch_request=batch_request, expectation_suite_name="orders_suite"
    )
    validator.show_progress_bars = False
    validator.expect_table_columns_to_match_ordered_list(
        ["order_id", "user_id", "status", "amount", "created_at"]
    )
    validator.expect_column_values_to_not_be_null("order_id")
    validator.expect_column_values_to_be_unique("order_id")
    validator.expect_column_values_to_be_in_set(
        "status", ["paid", "refunded", "canceled", "created"]
    )
    validator.expect_column_values_to_be_between(
        "amount", min_value=0, max_value=100000
    )
    validator.expect_table_row_count_to_be_between(min_value=800, max_value=1200)
    validator.save_expectation_suite(discard_failed_expectations=False)
    checkpoint = context.add_or_update_checkpoint(
        name="orders_checkpoint", validator=validator
    )
    return checkpoint.run()


def summarize(checkpoint_result):
    lines = []
    for vr in checkpoint_result.run_results.values():
        suite = vr["validation_result"] if isinstance(vr, dict) else vr
        for er in suite.results:
            etype = er.expectation_config.expectation_type
            kw = er.expectation_config.kwargs
            col = kw.get("column", "table")
            if er.success:
                continue
            r = er.result or {}
            lines.append(
                f"FAIL {etype}({col}) unexpected={r.get('unexpected_count', '-')} "
                f"observed={r.get('observed_value', '-')}"
            )
    return lines


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", default="")
    ap.add_argument("--mode", choices=["block", "warn"], default="block")
    ap.add_argument("--publish-dir", default="published")
    ap.add_argument("--label", default="")
    ap.add_argument("--rollback", action="store_true")
    args = ap.parse_args()

    pub = args.publish_dir
    os.makedirs(pub, exist_ok=True)
    cur, prev = os.path.join(pub, "current.csv"), os.path.join(pub, "prev.csv")
    manifest = os.path.join(pub, "manifest.txt")

    if args.rollback:
        if not os.path.exists(prev):
            print("ROLLBACK FAILED: no previous snapshot")
            return 1
        shutil.copy2(prev, cur)
        with open(manifest, "w", encoding="utf-8") as f:
            f.write(f"sha256={sha256(cur)}\nlabel=rollback\n")
        print(f"ROLLBACK OK sha256={sha256(cur)}")
        return 0

    if not args.data:
        ap.error("--data is required")

    try:
        result = run_checkpoint(args.data)
        passed = bool(result.success)
        details = summarize(result)
    except Exception as exc:  # 例如 schema 缺列：GE 抛 MetricResolutionError
        passed = False
        details = [f"ERROR {type(exc).__name__}: {exc}"]
    print(f"checkpoint success={passed} data={args.data} mode={args.mode}")
    for d in details:
        print("  " + d)

    if passed:
        if os.path.exists(cur):
            shutil.copy2(cur, prev)
        shutil.copy2(args.data, cur)
        with open(manifest, "w", encoding="utf-8") as f:
            f.write(f"sha256={sha256(cur)}\nlabel={args.label or os.path.basename(args.data)}\n")
        with open(os.path.join(pub, "status.json"), "w", encoding="utf-8") as f:
            json.dump({"status": "PASS", "sha256": sha256(cur)}, f)
        print(f"GATE PASS: published sha256={sha256(cur)}")
        return 0

    if args.mode == "warn":
        with open(os.path.join(pub, "DEGRADED"), "w", encoding="utf-8") as f:
            f.write("warn mode: validation failed but gate downgraded\n")
        print("GATE WARN: failures logged, downstream continues (exit 0); published snapshot unchanged")
        return 0

    with open(os.path.join(pub, "BLOCKED"), "w", encoding="utf-8") as f:
        f.write("block mode: validation failed\n")
    suffix = f" sha256={sha256(cur)}" if os.path.exists(cur) else " published=none"
    print(f"GATE BLOCK: downstream stopped (exit 1);{suffix}")
    return 1


if __name__ == "__main__":
    sys.exit(main())
