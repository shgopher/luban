select order_id, amount_cents
from {{ ref('dwd_trade_order_di') }}
where amount_cents < 0
