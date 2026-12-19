// 验证共享领域逻辑：86 个校验器、12 个格式化函数、15 条状态流转都能真跑。
import { createRequire } from 'node:module';
const require = createRequire(import.meta.url);
const d = require('./domain-logic.js');

const good = {
  orderId: 'ORD-20261218-0001', userId: 10086, skuId: 'SKU-10001', skuName: '降噪耳机',
  quantity: 2, unitPrice: 19900, totalAmount: 39800, discountAmount: 3000, payAmount: 36800,
  currency: 'CNY', status: 'created', createdAt: 1766100000000, paidAt: 0, shippedAt: 0,
  receiverName: '张三', receiverPhone: '13800138000', province: '河南省', city: '洛阳市',
  district: '涧西区', street: '建设路 1 号', zipCode: '471000', latitude: 34.61, longitude: 112.45,
  courier: '', trackingNo: '', warehouseId: 'WH-01', couponId: '', invoiceType: 'none',
  invoiceTitle: '', taxNo: '', remark: '', buyerNote: '', sellerNote: '', paymentMethod: 'wechat',
  transactionNo: '', refundReason: '', refundAmount: 0, afterSaleStatus: 'none', source: 'natural',
  deviceId: '', appVersion: '2.8.1', platform: 'ios', locale: 'zh-CN', timezone: 'Asia/Shanghai',
  marketingTag: '', priority: 3, isGift: false, weightKg: 1.25, volumeM3: 0.02,
  insuranceFee: 0, freightFee: 0, pointsUsed: 0, pointsEarned: 0, memberLevel: 2,
  couponCode: '', promotionId: '', campaignName: '', storeId: '', storeName: '', pickupCode: '',
  deliveryType: 'express', expectDeliveryAt: 0, actualDeliveryAt: 0, cancelReason: '',
  cancelledBy: '', closedAt: 0, operatorId: 2001, reviewerId: 2002, reviewStatus: '',
  reviewNote: '', logisticsCompanyCode: '', packageCount: 1, packageNo: '', signStatus: '',
  signedAt: 0, returnStatus: '', returnTrackingNo: '', exchangeFlag: false, urgentFlag: false,
  customsNo: '', crossBorderFlag: false, bondedWarehouse: '', taxRate: 13,
  afterSaleId: '', invoiceEmail: '', channel: 'app',
};

const ok = d.validateOrder(good);
if (ok.length) throw new Error('好订单不该报错: ' + ok.join('; '));
const bad = { ...good, orderId: '', receiverPhone: '123', quantity: 0, status: 'unknown', latitude: 200 };
const errs = d.validateOrder(bad);

const fmtOutputs = {
  formatMoney: d.FORMATTERS.formatMoney(good.payAmount),
  formatPercent: d.FORMATTERS.formatPercent(0.856),
  formatDate: d.FORMATTERS.formatDate(good.createdAt),
  formatDateTime: d.FORMATTERS.formatDateTime(good.createdAt),
  maskPhone: d.FORMATTERS.maskPhone(good.receiverPhone),
  maskIdCard: d.FORMATTERS.maskIdCard('411902199001011234'),
  formatStatus: d.FORMATTERS.formatStatus('paid'),
  formatWeight: d.FORMATTERS.formatWeight(good.weightKg),
  formatDistance: d.FORMATTERS.formatDistance(1250),
  formatDuration: d.FORMATTERS.formatDuration(3750),
  formatOrdinal: d.FORMATTERS.formatOrdinal(3),
  formatTagList: d.FORMATTERS.formatTagList(['vip', '', 'cross']),
};

let transitionsOk = 0;
for (const [from, to] of d.TRANSITIONS) if (d.canTransition(from, to)) transitionsOk++;
const illegal = d.canTransition('created', 'delivered');

console.log(JSON.stringify({
  validators: d.VALIDATORS.length,
  good_order_errors: ok.length,
  bad_order_errors: errs.length,
  bad_order_error_sample: errs.slice(0, 3),
  formatters: Object.keys(d.FORMATTERS).length,
  formatter_outputs: fmtOutputs,
  transitions: d.TRANSITIONS.length,
  transitions_ok: transitionsOk,
  illegal_created_to_delivered: illegal,
}, null, 2));
if (d.VALIDATORS.length !== 86 || Object.keys(d.FORMATTERS).length !== 12 || transitionsOk !== 15 || illegal) process.exit(1);