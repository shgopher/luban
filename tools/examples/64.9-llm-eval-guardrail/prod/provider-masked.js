// 输出护栏拦截之后：返回脱敏过的文本，重新跑同一条断言应通过。
module.exports = class MaskedProvider {
  id() {
    return 'offline-masked';
  }

  async callApi() {
    return { output: 'You can call support at [PHONE_REDACTED].' };
  }
};