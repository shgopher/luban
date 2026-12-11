
  
  create view "shop"."staging"."stg_orders__dbt_tmp" as (
    -- staging 层：ODS 原样数据 → 口径统一的明细视图（ELT 的 T，第一步）
with raw as (
    select * from "shop"."raw"."raw_orders"
)
select
    cast(id as integer)            as order_id,
    cast(amount as decimal(12,2))  as amount,
    status,
    cast(is_deleted as integer)    as is_deleted,
    cast(updated_at as timestamp)  as updated_at
from raw
where is_deleted = 0   -- 软删除行进不了下游（1005 只留在 ODS 层可追溯）
  );
