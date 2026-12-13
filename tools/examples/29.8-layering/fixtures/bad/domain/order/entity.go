package order

// 故意制造的第一处违规：领域层反向依赖基础设施层。
import _ "shop/order/infrastructure/persistence"
