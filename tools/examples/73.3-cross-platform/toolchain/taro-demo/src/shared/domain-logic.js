// 共享的订单领域逻辑样本（由 gen-logic.mjs 生成，勿手改）：
// 86 个字段校验器 + 12 个格式化函数 + 15 条状态流转，纯 JS，可在 Node / iOS / Android 复用。

const v_order_id = (v) => (typeof v === 'string' && v.trim().length > 0) ? null : "订单号不能为空";
const v_user_id = (v) => (Number.isInteger(v) && v > 0) ? null : "用户 ID 必须是正整数";
const v_sku_id = (v) => (typeof v === 'string' && v.trim().length > 0) ? null : "商品编码不能为空";
const v_sku_name = (v) => (typeof v === 'string' && v.length >= 1 && v.length <= 80) ? null : "商品名称长度要在 1 到 80 之间";
const v_quantity = (v) => (Number.isInteger(v) && v >= 1 && v <= 999) ? null : "数量要在 1 到 999 之间";
const v_unit_price = (v) => (Number.isInteger(v) && v >= 0) ? null : "单价必须是非负整数（单位：分）";
const v_total_amount = (v) => (Number.isInteger(v) && v >= 0) ? null : "商品总额必须是非负整数（单位：分）";
const v_discount_amount = (v) => (Number.isInteger(v) && v >= 0) ? null : "优惠金额必须是非负整数（单位：分）";
const v_pay_amount = (v) => (Number.isInteger(v) && v >= 0) ? null : "实付金额必须是非负整数（单位：分）";
const v_currency = (v) => (["CNY","USD","HKD"].includes(v)) ? null : "币种不在支持范围";
const v_status = (v) => (["created","paid","packed","shipped","delivered","completed","returning","refunded","cancelled","closed","rejected"].includes(v)) ? null : "订单状态不合法";
const v_created_at = (v) => (Number.isInteger(v) && v > 0) ? null : "创建时间必须是毫秒时间戳";
const v_paid_at = (v) => (Number.isInteger(v) && v >= 0) ? null : "支付时间必须是非负整数";
const v_shipped_at = (v) => (Number.isInteger(v) && v >= 0) ? null : "发货时间必须是非负整数";
const v_receiver_name = (v) => (typeof v === 'string' && v.length >= 1 && v.length <= 40) ? null : "收货人姓名长度不合法";
const v_receiver_phone = (v) => (/^1[3-9]\d{9}$/.test(v)) ? null : "收货手机号格式不合法";
const v_province = (v) => (typeof v === 'string' && v.length >= 2 && v.length <= 30) ? null : "省份名称长度不合法";
const v_city = (v) => (typeof v === 'string' && v.length >= 2 && v.length <= 30) ? null : "城市名称长度不合法";
const v_district = (v) => (typeof v === 'string' && v.length >= 2 && v.length <= 30) ? null : "区县名称长度不合法";
const v_street = (v) => (typeof v === 'string' && v.length >= 1 && v.length <= 120) ? null : "详细地址长度不合法";
const v_zip_code = (v) => (/^\d{6}$/.test(v)) ? null : "邮政编码必须是 6 位数字";
const v_latitude = (v) => (typeof v === 'number' && Number.isFinite(v) && v >= -90 && v <= 90) ? null : "纬度超出范围";
const v_longitude = (v) => (typeof v === 'number' && Number.isFinite(v) && v >= -180 && v <= 180) ? null : "经度超出范围";
const v_courier = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 40) ? null : "快递公司名称过长";
const v_tracking_no = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 40 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "运单号格式不合法";
const v_warehouse_id = (v) => (typeof v === 'string' && v.trim().length > 0) ? null : "仓库编码不能为空";
const v_channel = (v) => (["app","mini","h5","web","store"].includes(v)) ? null : "下单渠道不合法";
const v_coupon_id = (v) => (v === '' || typeof v === 'string') ? null : "优惠券编号必须是字符串";
const v_invoice_type = (v) => (["none","personal","company"].includes(v)) ? null : "发票类型不合法";
const v_invoice_title = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 100) ? null : "发票抬头过长";
const v_tax_no = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 30 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "税号格式不合法";
const v_remark = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 200) ? null : "备注过长";
const v_buyer_note = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 200) ? null : "买家留言过长";
const v_seller_note = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 200) ? null : "卖家备注过长";
const v_payment_method = (v) => (["wechat","alipay","card","balance","cash"].includes(v)) ? null : "支付方式不合法";
const v_transaction_no = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 64 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "支付流水号格式不合法";
const v_refund_reason = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 200) ? null : "退款原因过长";
const v_refund_amount = (v) => (Number.isInteger(v) && v >= 0) ? null : "退款金额必须是非负整数（单位：分）";
const v_after_sale_status = (v) => (["none","applying","approved","rejected","done"].includes(v)) ? null : "售后状态不合法";
const v_source = (v) => (["natural","ad","share","search","push"].includes(v)) ? null : "订单来源不合法";
const v_device_id = (v) => (v === '' || typeof v === 'string') ? null : "设备号必须是字符串";
const v_app_version = (v) => (/^\d+\.\d+\.\d+$/.test(v)) ? null : "版本号格式应为 x.y.z";
const v_platform = (v) => (["ios","android","web","miniapp"].includes(v)) ? null : "平台不合法";
const v_locale = (v) => (/^[a-z]{2}(-[A-Z]{2})?$/.test(v)) ? null : "语言地区格式不合法";
const v_timezone = (v) => (typeof v === 'string' && v.length >= 1 && v.length <= 64) ? null : "时区名称不能为空";
const v_marketing_tag = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 40) ? null : "营销标签过长";
const v_priority = (v) => (Number.isInteger(v) && v >= 0 && v <= 9) ? null : "优先级要在 0 到 9 之间";
const v_is_gift = (v) => (typeof v === 'boolean') ? null : "是否赠品必须是布尔值";
const v_weight_kg = (v) => (typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= 500) ? null : "重量超出范围";
const v_volume_m3 = (v) => (typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= 100) ? null : "体积超出范围";
const v_insurance_fee = (v) => (Number.isInteger(v) && v >= 0) ? null : "保价费必须是非负整数（单位：分）";
const v_freight_fee = (v) => (Number.isInteger(v) && v >= 0) ? null : "运费必须是非负整数（单位：分）";
const v_points_used = (v) => (Number.isInteger(v) && v >= 0 && v <= 1000000) ? null : "使用积分超出范围";
const v_points_earned = (v) => (Number.isInteger(v) && v >= 0 && v <= 1000000) ? null : "获得积分超出范围";
const v_member_level = (v) => (Number.isInteger(v) && v >= 0 && v <= 10) ? null : "会员等级超出范围";
const v_coupon_code = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 32 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "优惠码格式不合法";
const v_promotion_id = (v) => (v === '' || typeof v === 'string') ? null : "活动编号必须是字符串";
const v_campaign_name = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 80) ? null : "活动名称过长";
const v_store_id = (v) => (v === '' || typeof v === 'string') ? null : "门店编号必须是字符串";
const v_store_name = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 80) ? null : "门店名称过长";
const v_pickup_code = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 20 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "自提码格式不合法";
const v_delivery_type = (v) => (["post","express","pickup","instant"].includes(v)) ? null : "配送方式不合法";
const v_expect_delivery_at = (v) => (Number.isInteger(v) && v >= 0) ? null : "期望送达时间不合法";
const v_actual_delivery_at = (v) => (Number.isInteger(v) && v >= 0) ? null : "实际送达时间不合法";
const v_cancel_reason = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 200) ? null : "取消原因过长";
const v_cancelled_by = (v) => (["","buyer","seller","system"].includes(v)) ? null : "取消方不合法";
const v_closed_at = (v) => (Number.isInteger(v) && v >= 0) ? null : "关闭时间不合法";
const v_operator_id = (v) => (Number.isInteger(v) && v > 0) ? null : "操作人 ID 必须是正整数";
const v_reviewer_id = (v) => (Number.isInteger(v) && v > 0) ? null : "审核人 ID 必须是正整数";
const v_review_status = (v) => (["","pending","passed","rejected"].includes(v)) ? null : "审核状态不合法";
const v_review_note = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 200) ? null : "审核意见过长";
const v_logistics_company_code = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 20 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "物流公司编码格式不合法";
const v_package_count = (v) => (Number.isInteger(v) && v >= 1 && v <= 999) ? null : "包裹数要在 1 到 999 之间";
const v_package_no = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 40 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "包裹编号格式不合法";
const v_sign_status = (v) => (["","waiting","signed","refused"].includes(v)) ? null : "签收状态不合法";
const v_signed_at = (v) => (Number.isInteger(v) && v >= 0) ? null : "签收时间不合法";
const v_return_status = (v) => (["","none","applying","shipping","received","done"].includes(v)) ? null : "退货状态不合法";
const v_return_tracking_no = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 40 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "退货运单号格式不合法";
const v_exchange_flag = (v) => (typeof v === 'boolean') ? null : "是否换货必须是布尔值";
const v_urgent_flag = (v) => (typeof v === 'boolean') ? null : "是否加急必须是布尔值";
const v_customs_no = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 40 && /^[A-Za-z0-9_-]*$/.test(v)) ? null : "报关单号格式不合法";
const v_cross_border_flag = (v) => (typeof v === 'boolean') ? null : "是否跨境必须是布尔值";
const v_bonded_warehouse = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 60) ? null : "保税仓名称过长";
const v_tax_rate = (v) => (typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= 100) ? null : "税率超出范围";
const v_after_sale_id = (v) => (v === '' || typeof v === 'string') ? null : "售后单号必须是字符串";
const v_invoice_email = (v) => (typeof v === 'string' && v.length >= 0 && v.length <= 80) ? null : "收票邮箱过长";

const VALIDATORS = [
  ['orderId', v_order_id],
  ['userId', v_user_id],
  ['skuId', v_sku_id],
  ['skuName', v_sku_name],
  ['quantity', v_quantity],
  ['unitPrice', v_unit_price],
  ['totalAmount', v_total_amount],
  ['discountAmount', v_discount_amount],
  ['payAmount', v_pay_amount],
  ['currency', v_currency],
  ['status', v_status],
  ['createdAt', v_created_at],
  ['paidAt', v_paid_at],
  ['shippedAt', v_shipped_at],
  ['receiverName', v_receiver_name],
  ['receiverPhone', v_receiver_phone],
  ['province', v_province],
  ['city', v_city],
  ['district', v_district],
  ['street', v_street],
  ['zipCode', v_zip_code],
  ['latitude', v_latitude],
  ['longitude', v_longitude],
  ['courier', v_courier],
  ['trackingNo', v_tracking_no],
  ['warehouseId', v_warehouse_id],
  ['channel', v_channel],
  ['couponId', v_coupon_id],
  ['invoiceType', v_invoice_type],
  ['invoiceTitle', v_invoice_title],
  ['taxNo', v_tax_no],
  ['remark', v_remark],
  ['buyerNote', v_buyer_note],
  ['sellerNote', v_seller_note],
  ['paymentMethod', v_payment_method],
  ['transactionNo', v_transaction_no],
  ['refundReason', v_refund_reason],
  ['refundAmount', v_refund_amount],
  ['afterSaleStatus', v_after_sale_status],
  ['source', v_source],
  ['deviceId', v_device_id],
  ['appVersion', v_app_version],
  ['platform', v_platform],
  ['locale', v_locale],
  ['timezone', v_timezone],
  ['marketingTag', v_marketing_tag],
  ['priority', v_priority],
  ['isGift', v_is_gift],
  ['weightKg', v_weight_kg],
  ['volumeM3', v_volume_m3],
  ['insuranceFee', v_insurance_fee],
  ['freightFee', v_freight_fee],
  ['pointsUsed', v_points_used],
  ['pointsEarned', v_points_earned],
  ['memberLevel', v_member_level],
  ['couponCode', v_coupon_code],
  ['promotionId', v_promotion_id],
  ['campaignName', v_campaign_name],
  ['storeId', v_store_id],
  ['storeName', v_store_name],
  ['pickupCode', v_pickup_code],
  ['deliveryType', v_delivery_type],
  ['expectDeliveryAt', v_expect_delivery_at],
  ['actualDeliveryAt', v_actual_delivery_at],
  ['cancelReason', v_cancel_reason],
  ['cancelledBy', v_cancelled_by],
  ['closedAt', v_closed_at],
  ['operatorId', v_operator_id],
  ['reviewerId', v_reviewer_id],
  ['reviewStatus', v_review_status],
  ['reviewNote', v_review_note],
  ['logisticsCompanyCode', v_logistics_company_code],
  ['packageCount', v_package_count],
  ['packageNo', v_package_no],
  ['signStatus', v_sign_status],
  ['signedAt', v_signed_at],
  ['returnStatus', v_return_status],
  ['returnTrackingNo', v_return_tracking_no],
  ['exchangeFlag', v_exchange_flag],
  ['urgentFlag', v_urgent_flag],
  ['customsNo', v_customs_no],
  ['crossBorderFlag', v_cross_border_flag],
  ['bondedWarehouse', v_bonded_warehouse],
  ['taxRate', v_tax_rate],
  ['afterSaleId', v_after_sale_id],
  ['invoiceEmail', v_invoice_email],
];

function validateOrder(order) {
  const errors = [];
  for (const [field, fn] of VALIDATORS) {
    const err = fn(order[field]);
    if (err) errors.push(field + ': ' + err);
  }
  return errors;
}

const FORMATTERS = {
  formatMoney: (cents) => (cents / 100).toFixed(2),
  formatPercent: (v) => (v * 100).toFixed(1) + '%',
  formatDate: (ms) => new Date(ms).toISOString().slice(0, 10),
  formatDateTime: (ms) => new Date(ms).toISOString().replace('T', ' ').slice(0, 19),
  maskPhone: (p) => String(p).replace(/^(\d{3})\d{4}(\d{4})$/, '$1****$2'),
  maskIdCard: (s) => String(s).replace(/^(\d{4})\d+(\w{4})$/, '$1**********$2'),
  formatStatus: (s) => ({ created: '待支付', paid: '已支付', packed: '已打包', shipped: '已发货', delivered: '已签收', completed: '已完成', returning: '退货中', refunded: '已退款', cancelled: '已取消', closed: '已关闭', rejected: '已驳回' }[s] || s),
  formatWeight: (kg) => (kg >= 1 ? kg.toFixed(2) + 'kg' : Math.round(kg * 1000) + 'g'),
  formatDistance: (m) => (m >= 1000 ? (m / 1000).toFixed(1) + 'km' : Math.round(m) + 'm'),
  formatDuration: (s) => (s >= 3600 ? Math.floor(s / 3600) + 'h' + Math.floor((s % 3600) / 60) + 'm' : Math.floor(s / 60) + 'm' + (s % 60) + 's'),
  formatOrdinal: (n) => n + (n === 1 ? 'st' : n === 2 ? 'nd' : n === 3 ? 'rd' : 'th'),
  formatTagList: (tags) => tags.filter(Boolean).join(' / '),
};

const TRANSITIONS = [
  ['created', 'paid'],
  ['created', 'cancelled'],
  ['paid', 'packed'],
  ['paid', 'refunded'],
  ['packed', 'shipped'],
  ['packed', 'cancelled'],
  ['shipped', 'delivered'],
  ['shipped', 'returning'],
  ['delivered', 'completed'],
  ['delivered', 'returning'],
  ['returning', 'refunded'],
  ['returning', 'rejected'],
  ['rejected', 'closed'],
  ['refunded', 'closed'],
  ['cancelled', 'closed'],
];

const NEXT = {};
for (const [from, to] of TRANSITIONS) (NEXT[from] || (NEXT[from] = [])).push(to);
function canTransition(from, to) { return (NEXT[from] || []).includes(to); }
function nextStates(from) { return NEXT[from] || []; }

module.exports = { VALIDATORS, validateOrder, FORMATTERS, TRANSITIONS, canTransition, nextStates };
