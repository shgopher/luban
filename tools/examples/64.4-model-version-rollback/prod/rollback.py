"""可退命令：把模型别名切到指定版本，并打印切换耗时。

用法：python rollback.py <模型名> <别名> <版本号>
例：  python rollback.py churn stable 2
"""
from __future__ import annotations

import os
import sys
import time

os.environ.setdefault("MLFLOW_ALLOW_FILE_STORE", "true")
from mlflow import MlflowClient

if len(sys.argv) != 4:
    raise SystemExit("用法: python rollback.py <模型名> <别名> <版本号>")

name, alias, version = sys.argv[1], sys.argv[2], sys.argv[3]
uri = os.environ.get("MLFLOW_TRACKING_URI", "file:///work/mlruns")
client = MlflowClient(tracking_uri=uri)
t0 = time.perf_counter()
client.set_registered_model_alias(name, alias, version)
mv = client.get_model_version_by_alias(name, alias)
elapsed_ms = (time.perf_counter() - t0) * 1000
print(f"rollback: {name}@{alias} -> version {mv.version} (切换+读回 {elapsed_ms:.2f} ms)")
