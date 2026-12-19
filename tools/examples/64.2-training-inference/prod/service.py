"""生产版二：BentoML 1.4.40 模型服务，开启动态批处理。

服务只做两件事：按 MODEL_TAG 加载对应版本的权重；对一批样本打分。
打分耗时用 sleep 模拟：每批固定 20ms + 每条 0.1ms —— 和原理版同一组假设，
目的是让「批大小有没有凑起来」在延迟数字上看得见。
环境变量：
  MODEL_TAG=v1|v2      加载哪个版本的权重（回滚时改它重启）
  MAX_BATCH=16         最大批大小
  MAX_LATENCY_MS=200   攒批等待上限；模型耗时 20ms，必须明显大于它，否则会被判超载
  BATCHABLE=1|0        1=开动态批处理，0=关（对照用）
"""
from __future__ import annotations

import json
import os
import time
from pathlib import Path

import bentoml
import numpy as np

WORK = Path(os.environ.get("WORK", "/work"))
MODEL_TAG = os.environ.get("MODEL_TAG", "v1")
MAX_BATCH = int(os.environ.get("MAX_BATCH", "16"))
MAX_LATENCY_MS = int(os.environ.get("MAX_LATENCY_MS", "200"))
BATCHABLE = os.environ.get("BATCHABLE", "1") == "1"


def load_model(tag: str) -> dict:
    path = WORK / "models" / f"{tag}.json"
    if not path.exists():
        raise FileNotFoundError(f"model tag {tag!r} not found: {path}")
    return json.loads(path.read_text())


@bentoml.service(resources={"cpu": "1"})
class ChurnService:
    def __init__(self) -> None:
        self.model = load_model(MODEL_TAG)
        self.version = MODEL_TAG
        print(f"[init] model={MODEL_TAG} weights={self.model['weights']} batchable={BATCHABLE}", flush=True)

    def _score(self, samples: np.ndarray) -> np.ndarray:
        # samples 形状：(batch, 2)，两列分别是 age、clicks
        n = len(samples)
        time.sleep(0.020 + 0.0001 * n)  # 模拟 GPU/CPU 固定开销 + 边际开销
        w = np.array(self.model["weights"], dtype=np.float64)
        scores = samples.astype(np.float64) @ w
        print(f"[batch] size={n} version={self.version}", flush=True)
        return scores

    if BATCHABLE:
        @bentoml.api(batchable=True, batch_dim=0, max_batch_size=MAX_BATCH, max_latency_ms=MAX_LATENCY_MS)
        def predict(self, samples: np.ndarray) -> np.ndarray:
            return self._score(samples)
    else:
        @bentoml.api
        def predict(self, samples: np.ndarray) -> np.ndarray:
            return self._score(samples)