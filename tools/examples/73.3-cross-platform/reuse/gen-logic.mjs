// 生成共享领域逻辑样本：86 个字段校验器 + 12 个格式化函数 + 15 条状态流转。
// 生成的 domain-logic.js 是仓库里真实参与字节账的源码；改这个脚本就重新生成它。
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));

// [字段名, 规则类型, 参数..., 错误文案]
const FIELDS = [
  ['orderId', 'required', '订单号不能为空'],
  ['userId', 'uid', '用户 ID 必须是正整数'],
  ['skuId', 'required', '商品编码不能为空'],
  ['skuName', 'length', 1, 80, '商品名称长度要在 1 到 80 之间'],
  ['quantity', 'range', 1, 999, '数量要在 1 到 999 之间'],
  ['unitPrice', 'money', '单价必须是非负整数（单位：分）'],
  ['totalAmount', 'money', '商品总额必须是非负整数（单位：分）'],
  ['discountAmount', 'money', '优惠金额必须是非负整数（单位：分）'],
  ['payAmount', 'money', '实付金额必须是非负整数（单位：分）'],
  ['currency', 'enum', ['CNY', 'USD', 'HKD'], '币种不在支持范围'],
  ['status', 'enum', ['created', 'paid', 'packed', 'shipped', 'delivered', 'completed', 'returning', 'refunded', 'cancelled', 'closed', 'rejected'], '订单状态不合法'],
  ['createdAt', 'timestamp', '创建时间必须是毫秒时间戳'],
  ['paidAt', 'timestampOrZero', '支付时间必须是非负整数'],
  ['shippedAt', 'timestampOrZero', '发货时间必须是非负整数'],
  ['receiverName', 'length', 1, 40, '收货人姓名长度不合法'],
  ['receiverPhone', 'phone', '收货手机号格式不合法'],
  ['province', 'length', 2, 30, '省份名称长度不合法'],
  ['city', 'length', 2, 30, '城市名称长度不合法'],
  ['district', 'length', 2, 30, '区县名称长度不合法'],
  ['street', 'length', 1, 120, '详细地址长度不合法'],
  ['zipCode', 'zip', '邮政编码必须是 6 位数字'],
  ['latitude', 'coord', -90, 90, '纬度超出范围'],
  ['longitude', 'coord', -180, 180, '经度超出范围'],
  ['courier', 'length', 0, 40, '快递公司名称过长'],
  ['trackingNo', 'alnum', 0, 40, '运单号格式不合法'],
  ['warehouseId', 'required', '仓库编码不能为空'],
  ['channel', 'enum', ['app', 'mini', 'h5', 'web', 'store'], '下单渠道不合法'],
  ['couponId', 'optionalString', '优惠券编号必须是字符串'],
  ['invoiceType', 'enum', ['none', 'personal', 'company'], '发票类型不合法'],
  ['invoiceTitle', 'length', 0, 100, '发票抬头过长'],
  ['taxNo', 'alnum', 0, 30, '税号格式不合法'],
  ['remark', 'length', 0, 200, '备注过长'],
  ['buyerNote', 'length', 0, 200, '买家留言过长'],
  ['sellerNote', 'length', 0, 200, '卖家备注过长'],
  ['paymentMethod', 'enum', ['wechat', 'alipay', 'card', 'balance', 'cash'], '支付方式不合法'],
  ['transactionNo', 'alnum', 0, 64, '支付流水号格式不合法'],
  ['refundReason', 'length', 0, 200, '退款原因过长'],
  ['refundAmount', 'money', '退款金额必须是非负整数（单位：分）'],
  ['afterSaleStatus', 'enum', ['none', 'applying', 'approved', 'rejected', 'done'], '售后状态不合法'],
  ['source', 'enum', ['natural', 'ad', 'share', 'search', 'push'], '订单来源不合法'],
  ['deviceId', 'optionalString', '设备号必须是字符串'],
  ['appVersion', 'semver', '版本号格式应为 x.y.z'],
  ['platform', 'enum', ['ios', 'android', 'web', 'miniapp'], '平台不合法'],
  ['locale', 'locale', '语言地区格式不合法'],
  ['timezone', 'length', 1, 64, '时区名称不能为空'],
  ['marketingTag', 'length', 0, 40, '营销标签过长'],
  ['priority', 'range', 0, 9, '优先级要在 0 到 9 之间'],
  ['isGift', 'boolean', '是否赠品必须是布尔值'],
  ['weightKg', 'numberRange', 0, 500, '重量超出范围'],
  ['volumeM3', 'numberRange', 0, 100, '体积超出范围'],
  ['insuranceFee', 'money', '保价费必须是非负整数（单位：分）'],
  ['freightFee', 'money', '运费必须是非负整数（单位：分）'],
  ['pointsUsed', 'range', 0, 1000000, '使用积分超出范围'],
  ['pointsEarned', 'range', 0, 1000000, '获得积分超出范围'],
  ['memberLevel', 'range', 0, 10, '会员等级超出范围'],
  ['couponCode', 'alnum', 0, 32, '优惠码格式不合法'],
  ['promotionId', 'optionalString', '活动编号必须是字符串'],
  ['campaignName', 'length', 0, 80, '活动名称过长'],
  ['storeId', 'optionalString', '门店编号必须是字符串'],
  ['storeName', 'length', 0, 80, '门店名称过长'],
  ['pickupCode', 'alnum', 0, 20, '自提码格式不合法'],
  ['deliveryType', 'enum', ['post', 'express', 'pickup', 'instant'], '配送方式不合法'],
  ['expectDeliveryAt', 'timestampOrZero', '期望送达时间不合法'],
  ['actualDeliveryAt', 'timestampOrZero', '实际送达时间不合法'],
  ['cancelReason', 'length', 0, 200, '取消原因过长'],
  ['cancelledBy', 'enum', ['', 'buyer', 'seller', 'system'], '取消方不合法'],
  ['closedAt', 'timestampOrZero', '关闭时间不合法'],
  ['operatorId', 'uid', '操作人 ID 必须是正整数'],
  ['reviewerId', 'uid', '审核人 ID 必须是正整数'],
  ['reviewStatus', 'enum', ['', 'pending', 'passed', 'rejected'], '审核状态不合法'],
  ['reviewNote', 'length', 0, 200, '审核意见过长'],
  ['logisticsCompanyCode', 'alnum', 0, 20, '物流公司编码格式不合法'],
  ['packageCount', 'range', 1, 999, '包裹数要在 1 到 999 之间'],
  ['packageNo', 'alnum', 0, 40, '包裹编号格式不合法'],
  ['signStatus', 'enum', ['', 'waiting', 'signed', 'refused'], '签收状态不合法'],
  ['signedAt', 'timestampOrZero', '签收时间不合法'],
  ['returnStatus', 'enum', ['', 'none', 'applying', 'shipping', 'received', 'done'], '退货状态不合法'],
  ['returnTrackingNo', 'alnum', 0, 40, '退货运单号格式不合法'],
  ['exchangeFlag', 'boolean', '是否换货必须是布尔值'],
  ['urgentFlag', 'boolean', '是否加急必须是布尔值'],
  ['customsNo', 'alnum', 0, 40, '报关单号格式不合法'],
  ['crossBorderFlag', 'boolean', '是否跨境必须是布尔值'],
  ['bondedWarehouse', 'length', 0, 60, '保税仓名称过长'],
  ['taxRate', 'numberRange', 0, 100, '税率超出范围'],
  ['afterSaleId', 'optionalString', '售后单号必须是字符串'],
  ['invoiceEmail', 'length', 0, 80, '收票邮箱过长'],
];

if (FIELDS.length !== 86) throw new Error(`字段数应为 86，实际 ${FIELDS.length}`);

const fmt = (name) => name.replace(/[A-Z]/g, (m) => '_' + m.toLowerCase());

function validatorCode([name, kind, ...rest]) {
  const a = rest[0], b = rest[1], c = rest[2];
  let message;
  if (kind === 'enum') message = b;
  else {
    const strs = [a, b, c].filter((x) => typeof x === 'string');
    message = strs[strs.length - 1];
  }
  let cond;
  switch (kind) {
    case 'required': cond = `typeof v === 'string' && v.trim().length > 0`; break;
    case 'uid': cond = `Number.isInteger(v) && v > 0`; break;
    case 'length': cond = `typeof v === 'string' && v.length >= ${a} && v.length <= ${b}`; break;
    case 'range': cond = `Number.isInteger(v) && v >= ${a} && v <= ${b}`; break;
    case 'money': cond = `Number.isInteger(v) && v >= 0`; break;
    case 'enum': cond = `${JSON.stringify(a)}.includes(v)`; break;
    case 'timestamp': cond = `Number.isInteger(v) && v > 0`; break;
    case 'timestampOrZero': cond = `Number.isInteger(v) && v >= 0`; break;
    case 'phone': cond = `/^1[3-9]\\d{9}$/.test(v)`; break;
    case 'zip': cond = `/^\\d{6}$/.test(v)`; break;
    case 'coord': cond = `typeof v === 'number' && Number.isFinite(v) && v >= ${a} && v <= ${b}`; break;
    case 'alnum': cond = `typeof v === 'string' && v.length >= ${a} && v.length <= ${b} && /^[A-Za-z0-9_-]*$/.test(v)`; break;
    case 'optionalString': cond = `v === '' || typeof v === 'string'`; break;
    case 'semver': cond = `/^\\d+\\.\\d+\\.\\d+$/.test(v)`; break;
    case 'locale': cond = `/^[a-z]{2}(-[A-Z]{2})?$/.test(v)`; break;
    case 'boolean': cond = `typeof v === 'boolean'`; break;
    case 'numberRange': cond = `typeof v === 'number' && Number.isFinite(v) && v >= ${a} && v <= ${b}`; break;
    default: throw new Error('unknown kind ' + kind);
  }
  return `const ${'v_' + fmt(name)} = (v) => (${cond}) ? null : ${JSON.stringify(message)};`;
}

const TRANSITIONS = [
  ['created', 'paid'], ['created', 'cancelled'], ['paid', 'packed'], ['paid', 'refunded'],
  ['packed', 'shipped'], ['packed', 'cancelled'], ['shipped', 'delivered'], ['shipped', 'returning'],
  ['delivered', 'completed'], ['delivered', 'returning'], ['returning', 'refunded'],
  ['returning', 'rejected'], ['rejected', 'closed'], ['refunded', 'closed'], ['cancelled', 'closed'],
];
if (TRANSITIONS.length !== 15) throw new Error(`流转数应为 15，实际 ${TRANSITIONS.length}`);

const lines = [];
lines.push('// 共享的订单领域逻辑样本（由 gen-logic.mjs 生成，勿手改）：');
lines.push('// 86 个字段校验器 + 12 个格式化函数 + 15 条状态流转，纯 JS，可在 Node / iOS / Android 复用。');
lines.push('');
for (const f of FIELDS) lines.push(validatorCode(f));
lines.push('');
lines.push('const VALIDATORS = [');
for (const f of FIELDS) lines.push(`  ['${f[0]}', v_${fmt(f[0])}],`);
lines.push('];');
lines.push('');
lines.push(`function validateOrder(order) {
  const errors = [];
  for (const [field, fn] of VALIDATORS) {
    const err = fn(order[field]);
    if (err) errors.push(field + ': ' + err);
  }
  return errors;
}`);
lines.push('');
lines.push(`const FORMATTERS = {
  formatMoney: (cents) => (cents / 100).toFixed(2),
  formatPercent: (v) => (v * 100).toFixed(1) + '%',
  formatDate: (ms) => new Date(ms).toISOString().slice(0, 10),
  formatDateTime: (ms) => new Date(ms).toISOString().replace('T', ' ').slice(0, 19),
  maskPhone: (p) => String(p).replace(/^(\\d{3})\\d{4}(\\d{4})$/, '$1****$2'),
  maskIdCard: (s) => String(s).replace(/^(\\d{4})\\d+(\\w{4})$/, '$1**********$2'),
  formatStatus: (s) => ({ created: '待支付', paid: '已支付', packed: '已打包', shipped: '已发货', delivered: '已签收', completed: '已完成', returning: '退货中', refunded: '已退款', cancelled: '已取消', closed: '已关闭', rejected: '已驳回' }[s] || s),
  formatWeight: (kg) => (kg >= 1 ? kg.toFixed(2) + 'kg' : Math.round(kg * 1000) + 'g'),
  formatDistance: (m) => (m >= 1000 ? (m / 1000).toFixed(1) + 'km' : Math.round(m) + 'm'),
  formatDuration: (s) => (s >= 3600 ? Math.floor(s / 3600) + 'h' + Math.floor((s % 3600) / 60) + 'm' : Math.floor(s / 60) + 'm' + (s % 60) + 's'),
  formatOrdinal: (n) => n + (n === 1 ? 'st' : n === 2 ? 'nd' : n === 3 ? 'rd' : 'th'),
  formatTagList: (tags) => tags.filter(Boolean).join(' / '),
};`);
lines.push('');
lines.push('const TRANSITIONS = [');
for (const [from, to] of TRANSITIONS) lines.push(`  ['${from}', '${to}'],`);
lines.push('];');
lines.push('');
lines.push(`const NEXT = {};
for (const [from, to] of TRANSITIONS) (NEXT[from] || (NEXT[from] = [])).push(to);
function canTransition(from, to) { return (NEXT[from] || []).includes(to); }
function nextStates(from) { return NEXT[from] || []; }`);
lines.push('');
lines.push('module.exports = { VALIDATORS, validateOrder, FORMATTERS, TRANSITIONS, canTransition, nextStates };');

const out = lines.join('\n') + '\n';
fs.writeFileSync(path.join(here, 'domain-logic.js'), out);
console.log(`wrote domain-logic.js: ${Buffer.byteLength(out, 'utf8')} bytes, ${FIELDS.length} validators, 12 formatters, ${TRANSITIONS.length} transitions`);