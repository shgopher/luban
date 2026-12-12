namespace go order

struct CreateOrderRequest {
  1: string sku,
  2: i32 qty,
  3: string traceId,
}

struct CreateOrderReply {
  1: string orderId,
  2: i32 totalCents,
}

service OrderService {
  CreateOrderReply CreateOrder(1: CreateOrderRequest req),
}
