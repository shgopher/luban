"""生产版一：用 MLflow 3.18.2（mlflow-skinny）记录一次可复现的训练。

做四件事：
  1. 按种子生成一份固定的训练/测试数据（数据快照，算 sha256）；
  2. 同一份代码 + 同一份数据，用种子 42 训练两次、种子 7 训练一次，各记一个 run；
  3. 注册模型版本并把 alias「champion」指向 v2，再回滚到 v1；
  4. 打印 run 对比表与 alias 当前指向，便于核对。
"""
from __future__ import annotations

import hashlib
import json
import os
import pickle
import platform
import sys
from pathlib import Path

os.environ.setdefault("MLFLOW_ALLOW_FILE_STORE", "true")  # MLflow 3.x 文件后端需显式允许
os.environ.setdefault("GIT_PYTHON_REFRESH", "quiet")
import mlflow
import sklearn
from mlflow import MlflowClient
from sklearn.linear_model import SGDClassifier
from sklearn.metrics import roc_auc_score
import numpy as np

WORK = Path(os.environ.get("WORK", "/work"))
DATA = WORK / "data"
MODELS = WORK / "models"
DB_URI = str(WORK / "mlruns")  # 单机用文件后端；生产用 mlflow server + 数据库


def sha256_file(p: Path) -> str:
    return hashlib.sha256(p.read_bytes()).hexdigest()[:12]


def make_data(seed: int = 2026, n: int = 200) -> None:
    """一次生成、之后固定不变：这就是数据快照。"""
    DATA.mkdir(parents=True, exist_ok=True)
    rng = np.random.RandomState(seed)
    age = rng.randint(18, 60, n).astype(float)
    clicks = rng.randint(0, 20, n).astype(float)
    logits = 0.04 * (age - 35) + 0.15 * (clicks - 8) + rng.normal(0, 1.2, n)
    y = (logits > 0).astype(int)
    rows = np.column_stack([age, clicks, y]).astype(str)
    split = int(n * 0.8)
    (DATA / "train.csv").write_text("age,clicks,label\n" + "\n".join(",".join(r) for r in rows[:split]) + "\n")
    (DATA / "test.csv").write_text("age,clicks,label\n" + "\n".join(",".join(r) for r in rows[split:]) + "\n")


def load_csv(name: str) -> tuple[np.ndarray, np.ndarray]:
    lines = (DATA / name).read_text().strip().splitlines()[1:]
    arr = np.array([[float(x) for x in line.split(",")] for line in lines])
    return arr[:, :2], arr[:, 2].astype(int)


def train_and_log(seed: int, run_name: str) -> str:
    x_tr, y_tr = load_csv("train.csv")
    x_te, y_te = load_csv("test.csv")
    with mlflow.start_run(run_name=run_name) as run:
        mlflow.log_params({
            "seed": seed,
            "data_snapshot": sha256_file(DATA / "train.csv"),
            "code_sha256": sha256_file(Path(__file__)),
            "python": platform.python_version(),
            "sklearn": sklearn.__version__,
            "model": "SGDClassifier(loss=log_loss)",
        })
        clf = SGDClassifier(loss="log_loss", random_state=seed, max_iter=30, eta0=0.05, learning_rate="constant")
        clf.fit(x_tr, y_tr)
        auc = roc_auc_score(y_te, clf.predict_proba(x_te)[:, 1])
        mlflow.log_metric("auc", auc)
        mlflow.log_dict({"features": ["age", "clicks"], "order": ["age", "clicks"], "schema": "float64"}, "feature_spec.json")
        MODELS.mkdir(parents=True, exist_ok=True)
        pkl = MODELS / f"model_{run_name.replace('=', '_')}.pkl"
        with pkl.open("wb") as f:
            pickle.dump(clf, f)
        mlflow.log_artifact(str(pkl), artifact_path="model")
        run_id = run.info.run_id
        print(f"logged run={run_name:<10} run_id={run_id[:8]} seed={seed} auc={auc:.4f}")
        return run_id


def main() -> None:
    make_data()
    mlflow.set_tracking_uri(DB_URI)
    exp_id = mlflow.set_experiment("churn-training").experiment_id
    client = MlflowClient()

    r1 = train_and_log(42, "seed=42-a")
    r2 = train_and_log(42, "seed=42-b")
    r3 = train_and_log(7, "seed=7")

    # 注册两个模型版本：v1 来自 seed=42，v2 来自 seed=7
    client.create_registered_model("churn")
    v1 = client.create_model_version("churn", source=f"runs:/{r1}/model/model_seed_42-a.pkl", run_id=r1)
    v2 = client.create_model_version("churn", source=f"runs:/{r3}/model/model_seed_7.pkl", run_id=r3)
    client.set_registered_model_alias("churn", "champion", v2.version)
    cur = client.get_model_version_by_alias("churn", "champion")
    print(f"alias champion -> version {cur.version} (source_run={cur.run_id[:8]})")

    # 回滚：把 champion 指回 v1
    client.set_registered_model_alias("churn", "champion", v1.version)
    cur = client.get_model_version_by_alias("churn", "champion")
    print(f"rollback champion -> version {cur.version} (source_run={cur.run_id[:8]})")

    runs = client.search_runs([exp_id], order_by=["attributes.start_time ASC"])
    print("\n=== MLflow runs（同一份数据快照 / 同一份代码）===")
    print(f"{'run_name':<12}{'seed':<6}{'auc':<8}{'data_snapshot':<16}{'run_id'}")
    for r in runs:
        print(f"{r.data.tags.get('mlflow.runName', ''):<12}{r.data.params['seed']:<6}"
              f"{r.data.metrics['auc']:<8.4f}{r.data.params['data_snapshot']:<16}{r.info.run_id[:8]}")


if __name__ == "__main__":
    sys.exit(main())