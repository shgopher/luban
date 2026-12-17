{{ config(
    materialized='incremental',
    unique_key='dt',
    incremental_strategy='delete+insert'
) }}

select
    dt,
    sum(case when status = 'paid' then 1 else 0 end)::int as paid_orders,
    sum(case when status in ('paid', 'refunded') then amount_cents else 0 end)::bigint as gmv_cents,
    sum(case when status = 'refunded' then amount_cents else 0 end)::bigint as refund_cents,
    sum(case when status in ('paid', 'refunded') then amount_cents else 0 end)
      - sum(case when status = 'refunded' then amount_cents else 0 end) as net_cents
from {{ ref('dwd_trade_order_di') }}
where status in ('paid', 'refunded')
{% if is_incremental() %}
  and dt >= '{{ var("lookback_from") }}'
{% endif %}
group by dt
