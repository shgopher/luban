from datetime import datetime, timedelta

from airflow import DAG
from airflow.operators.bash import BashOperator
from airflow.sensors.filesystem import FileSensor

DATA = "/work/data"
SCRIPTS = "/work/scripts"

default_args = {
    "owner": "data-platform",
    "retries": 2,
    "retry_delay": timedelta(seconds=3),
}

with DAG(
    dag_id="batch_orders",
    start_date=datetime(2026, 12, 12),
    schedule="@daily",
    catchup=False,
    default_args=default_args,
    tags=["61.3"],
) as dag:
    wait_ods = FileSensor(
        task_id="wait_ods_orders",
        filepath=f"{DATA}/ods/orders/{{{{ ds }}}}/_SUCCESS",
        poke_interval=2,
        timeout=10,
        mode="reschedule",
    )
    dwd = BashOperator(
        task_id="dwd_orders",
        bash_command=f"{SCRIPTS}/dwd.sh {{{{ ds }}}}",
        pool="critical_path",
        priority_weight=100,
        weight_rule="absolute",
    )
    dws = BashOperator(
        task_id="dws_orders",
        bash_command=f"{SCRIPTS}/dws.sh {{{{ ds }}}}",
        pool="critical_path",
        priority_weight=100,
        weight_rule="absolute",
    )
    ads = BashOperator(
        task_id="ads_orders",
        bash_command=f"{SCRIPTS}/ads.sh {{{{ ds }}}}",
        pool="critical_path",
        priority_weight=100,
        weight_rule="absolute",
    )

    wait_ods >> dwd >> dws >> ads