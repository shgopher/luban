-- fct_orders：按 order_id 增量加载的事实表（幂等：重跑不重复）
{{ config(
    materialized='incremental',
    unique_key='order_id',
    incremental_strategy='delete+insert'
) }}

select
    order_id,
    amount,
    status,
    updated_at
from {{ ref('stg_orders') }}

{% if is_incremental() %}
  -- 增量窗口：只取目标表最新水位之后有变化的行
  where updated_at > (select coalesce(max(updated_at), timestamp '1970-01-01 00:00:00') from {{ this }})
{% endif %}
