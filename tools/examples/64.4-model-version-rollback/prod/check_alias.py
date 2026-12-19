"""回滚后校验：按别名加载模型并打分，确认拿到的是切回后的版本。

用法：python check_alias.py <模型名> <别名>
"""
from __future__ import annotations

import os
import sys

os.environ.setdefault("MLFLOW_ALLOW_FILE_STORE", "true")
import pandas as pd
import mlflow
from mlflow import MlflowClient

if len(sys.argv) != 3:
    raise SystemExit("用法: python check_alias.py <模型名> <别名>")

name, alias = sys.argv[1], sys.argv[2]
uri = os.environ.get("MLFLOW_TRACKING_URI", "file:///work/mlruns")
mlflow.set_tracking_uri(uri)
client = MlflowClient(tracking_uri=uri)
mv = client.get_model_version_by_alias(name, alias)
model = mlflow.sklearn.load_model(f"models:/{name}@{alias}")
df = pd.DataFrame([[50.0, 15.0]], columns=["age", "clicks"])
prob = model.predict_proba(df)[0, 1]
print(f"{name}@{alias} -> version {mv.version} (run_id={mv.run_id[:8]})")
print(f"P(churn | age=50, clicks=15) = {prob:.4f}")
