
    

    create  table
      "shop"."marts"."fct_orders__dbt_tmp"
  
    
    as (
      -- fct_orders：按 order_id 增量加载的事实表（幂等：重跑不重复）


select
    order_id,
    amount,
    status,
    updated_at
from "shop"."staging"."stg_orders"


    );
    
  
  