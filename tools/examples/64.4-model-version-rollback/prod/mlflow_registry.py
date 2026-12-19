"""生产版：MLflow 3.18.2 模型注册表 —— 注册版本、别名、失败路径与误发布现场。

做五件事：
  1. 生成一份固定训练/测试数据（数据快照，算 sha256）；
  2. 训练 v1/v2/v3 三个版本并带输入输出签名、特征 spec、离线指标注册进注册表；
  3. 设别名 stable -> v2、canary -> v3，按别名加载并打印预测；
  4. 演示两条真实失败路径：别名写错、请求少一列特征；
  5. 模拟误发布：把 stable 指向坏版本 v3，把现场留给 rollback.py 切回。
"""
from __future__ import annotations

import hashlib
import json
import os
import platform
import sys
import warnings
from pathlib import Path

os.environ.setdefault("MLFLOW_ALLOW_FILE_STORE", "true")
os.environ.setdefault("GIT_PYTHON_REFRESH", "quiet")

import numpy as np
import pandas as pd
import sklearn
import mlflow
from mlflow import MlflowClient
from mlflow.models import infer_signature
from sklearn.linear_model import SGDClassifier
from sklearn.metrics import roc_auc_score
from sklearn.exceptions import ConvergenceWarning

warnings.filterwarnings("ignore", category=ConvergenceWarning)  # v1 故意欠训练，不需要收敛告警

WORK = Path(os.environ.get("WORK", "/work"))
DATA = WORK / "data"
TRACKING = WORK / "mlruns"
MODEL_NAME = "churn"


def sha256_file(p: Path) -> str:
    return hashlib.sha256(p.read_bytes()).hexdigest()[:12]


def make_data(seed: int = 2026, n: int = 300) -> None:
    DATA.mkdir(parents=True, exist_ok=True)
    rng = np.random.RandomState(seed)
    age = rng.randint(18, 60, n).astype(float)
    clicks = rng.randint(0, 20, n).astype(float)
    logits = 0.06 * (age - 35) + 0.25 * (clicks - 8) + rng.normal(0, 0.8, n)
    y = (logits > 0).astype(int)
    df = pd.DataFrame({"age": age, "clicks": clicks, "label": y})
    split = int(n * 0.8)
    df.iloc[:split].to_csv(DATA / "train.csv", index=False)
    df.iloc[split:].to_csv(DATA / "test.csv", index=False)


def load_csv(name: str):
    df = pd.read_csv(DATA / name)
    return df[["age", "clicks"]], df["label"].to_numpy()


def train_and_log(version_name: str, seed: int, eta0: float, max_iter: int,
                  flip_labels: bool = False) -> dict:
    x_tr, y_tr = load_csv("train.csv")
    x_te, y_te = load_csv("test.csv")
    y_fit = 1 - y_tr if flip_labels else y_tr
    clf = SGDClassifier(loss="log_loss", random_state=seed, max_iter=max_iter, eta0=eta0,
                        learning_rate="constant")
    clf.fit(x_tr, y_fit)
    auc = float(roc_auc_score(y_te, clf.predict_proba(x_te)[:, 1]))
    with mlflow.start_run(run_name=version_name) as run:
        mlflow.log_params({
            "version_name": version_name,
            "seed": seed,
            "eta0": eta0,
            "max_iter": max_iter,
            "flip_labels": flip_labels,
            "data_snapshot": sha256_file(DATA / "train.csv"),
            "feature_version": "feature-spec@v1",
            "code_sha256": sha256_file(Path(__file__)),
            "sklearn": sklearn.__version__,
            "python": platform.python_version(),
        })
        mlflow.log_metric("auc", auc)
        mlflow.log_dict(
            {"features": ["age", "clicks"], "order": ["age", "clicks"],
             "types": {"age": "float64", "clicks": "float64"},
             "time_semantics": "clicks = 最近 7 天点击次数，按请求时刻取"},
            "feature_spec.json",
        )
        signature = infer_signature(x_te, clf.predict(x_te))
        info = mlflow.sklearn.log_model(
            clf, name="model", signature=signature, input_example=x_te.head(2)
        )
        run_id = run.info.run_id
    mv = mlflow.register_model(info.model_uri, MODEL_NAME)
    return {"version": mv.version, "name": version_name, "run_id": run_id, "auc": auc,
            "data_snapshot": sha256_file(DATA / "train.csv"), "feature_version": "feature-spec@v1"}


def model_dir_hash(version: str) -> str:
    model_file = Path(mlflow.artifacts.download_artifacts(
        f"models:/{MODEL_NAME}/{version}/model.skops"))
    root = model_file.parent
    h = hashlib.sha256()
    for p in sorted(x for x in root.rglob("*") if x.is_file()):
        h.update(p.relative_to(root).as_posix().encode())
        h.update(p.read_bytes())
    return h.hexdigest()[:12]


def predict_by_alias(alias: str, sample: list[list[float]]) -> str:
    model = mlflow.pyfunc.load_model(f"models:/{MODEL_NAME}@{alias}")
    df = pd.DataFrame(sample, columns=["age", "clicks"])
    return model.predict(df).tolist()


def main() -> None:
    make_data()
    mlflow.set_tracking_uri(TRACKING.as_uri())
    mlflow.set_experiment("churn-registry-demo")
    client = MlflowClient(tracking_uri=TRACKING.as_uri())
    client.create_registered_model(MODEL_NAME)

    rows = [
        train_and_log("v1", seed=7, eta0=0.050, max_iter=200),  # 旧版本，欠训练
        train_and_log("v2", seed=42, eta0=0.010, max_iter=5),   # 当前稳定版
        train_and_log("v3", seed=0, eta0=0.050, max_iter=200, flip_labels=True),  # 标签弄反的坏模型
    ]

    print("=== 注册表里的不可变版本 ===")
    print(f"{'version':<8}{'name':<6}{'auc':<8}{'data_snapshot':<15}{'artifact_sha256':<18}{'run_id'}")
    for r in rows:
        print(f"{r['version']:<8}{r['name']:<6}{r['auc']:<8.4f}"
              f"{r['data_snapshot']:<15}{model_dir_hash(r['version']):<18}{r['run_id'][:8]}")

    v1, v2, v3 = rows
    client.set_registered_model_alias(MODEL_NAME, "stable", v2["version"])
    client.set_registered_model_alias(MODEL_NAME, "canary", v3["version"])
    print("\n=== 别名指针 ===")
    for alias in ("stable", "canary"):
        mv = client.get_model_version_by_alias(MODEL_NAME, alias)
        print(f"alias {alias:<6} -> version {mv.version} (run_id={mv.run_id[:8]})")

    print("\n=== 按别名加载并预测 age=50, clicks=15 ===")
    print("stable 预测:", predict_by_alias("stable", [[50.0, 15.0]]))
    print("canary 预测:", predict_by_alias("canary", [[50.0, 15.0]]))

    print("\n=== 失败路径 1：别名写错 churn@prod ===")
    try:
        client.get_model_version_by_alias(MODEL_NAME, "prod")
    except Exception as e:  # noqa: BLE001
        print(type(e).__name__ + ": " + " ".join(str(e).split())[:500])

    print("\n=== 失败路径 2：请求少一列 clicks ===")
    try:
        model = mlflow.pyfunc.load_model(f"models:/{MODEL_NAME}@stable")
        model.predict(pd.DataFrame([[50.0]], columns=["age"]))
    except Exception as e:  # noqa: BLE001
        print(type(e).__name__ + ": " + " ".join(str(e).split())[:500])

    print("\n=== 误发布：把 stable 指向坏版本 v3 ===")
    client.set_registered_model_alias(MODEL_NAME, "stable", v3["version"])
    mv = client.get_model_version_by_alias(MODEL_NAME, "stable")
    print(f"stable -> version {mv.version} (auc={v3['auc']:.4f})")
    print("stable 预测:", predict_by_alias("stable", [[50.0, 15.0]]))
    print("现场留给 rollback.py：把 stable 切回 v2")
    print("\n=== 不动制品校验：别名来回切之后 v2 的制品目录 sha256 ===")
    print("v2 artifact_sha256 =", model_dir_hash(v2["version"]))


if __name__ == "__main__":
    sys.exit(main())
