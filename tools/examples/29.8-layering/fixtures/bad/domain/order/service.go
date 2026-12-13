package order

// 故意制造的第二处违规：订单聚合直接 import 库存聚合。
import _ "shop/order/domain/inventory"
