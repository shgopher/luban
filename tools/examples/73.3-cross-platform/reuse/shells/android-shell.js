// Android 薄壳：只做平台适配（WebView 消息桥、Activity 生命周期、系统返回键），业务规则全部来自共享逻辑。
const domain = require('./domain-logic.js');

function bootstrapAndroid({ bridge, onSubmit }) {
  const state = { order: null, lastError: null };
  bridge.on('form:submit', (payload) => {
    const errors = domain.validateOrder(payload.order);
    if (errors.length) {
      state.lastError = errors.slice(0, 3).join(' | ');
      return bridge.post('form:error', { errors });
    }
    state.order = payload.order;
    const amount = domain.FORMATTERS.formatMoney(payload.order.payAmount);
    const canPay = domain.canTransition(payload.order.status, 'paid');
    onSubmit({ amount, canPay, page: 'android-checkout' });
  });
  bridge.on('order:advance', ({ from, to }) => {
    if (!domain.canTransition(from, to)) throw new Error('bad transition ' + from + ' -> ' + to);
    bridge.post('order:advanced', { from, to, label: domain.FORMATTERS.formatStatus(to) });
  });
  return state;
}

module.exports = { bootstrapAndroid };