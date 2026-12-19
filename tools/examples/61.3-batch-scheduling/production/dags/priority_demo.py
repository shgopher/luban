from datetime import datetime

from airflow import DAG
from airflow.operators.bash import BashOperator

# 演示 pool 限流与 priority_weight：hold 先占住唯一槽位 12 秒，high/low 在它结束后同时就绪
with DAG(
    dag_id="priority_demo",
    start_date=datetime(2026, 12, 12),
    schedule=None,
    catchup=False,
    max_active_runs=1,
    tags=["61.3"],
) as dag:
    hold = BashOperator(
        task_id="hold_slot",
        bash_command="sleep 12; echo hold_done",
        pool="critical_path",
        priority_weight=1000,
        weight_rule="absolute",
    )
    low = BashOperator(
        task_id="low_priority",
        bash_command="echo low_done",
        pool="critical_path",
        priority_weight=1,
        weight_rule="absolute",
    )
    high = BashOperator(
        task_id="high_priority",
        bash_command="echo high_done",
        pool="critical_path",
        priority_weight=100,
        weight_rule="absolute",
    )

    hold >> [high, low]