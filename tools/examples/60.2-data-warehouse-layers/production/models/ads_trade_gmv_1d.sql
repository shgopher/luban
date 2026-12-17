{{ config(materialized='table') }}

select
    dt,
    round(gmv_cents / 100.0, 2) as gmv_yuan,
    round(net_cents / 100.0, 2) as net_yuan,
    case when gmv_cents = 0 then 0
         else round(refund_cents * 1.0 / gmv_cents, 4) end as refund_rate
from {{ ref('dws_trade_sales_1d') }}
