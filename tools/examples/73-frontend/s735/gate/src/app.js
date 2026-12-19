// 商品列表页的格式化工具（正常大小，过预算）
export function formatPrice(cents) {
  return '¥' + (cents / 100).toFixed(2)
}
export function discount(price, rate) {
  if (rate < 0 || rate > 1) throw new Error('bad rate')
  return Math.round(price * (1 - rate))
}
