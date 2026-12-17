{{ config(
    materialized='incremental',
    unique_key='order_id',
    incremental_strategy='delete+insert'
) }}

with ranked as (
    select order_id, user_id, amount_cents, status, updated_at, dt,
           row_number() over (
               partition by order_id
               order by updated_at desc, batch_id desc
           ) as rn
    from {{ source('raw', 'ods_orders') }}
)
select order_id, user_id, amount_cents, status, updated_at, dt
from ranked
where rn = 1
{% if is_incremental() %}
  -- 演示用固定回溯起点；生产中按迟到窗口/受影响事件日期计算
  and dt >= '{{ var("lookback_from") }}'
{% endif %}
