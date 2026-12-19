// 固定返回的离线 Provider：不调用外部模型、不要 API key，只用来验证评测流水线本身可复现。
module.exports = class OfflineQAProvider {
  id() {
    return 'offline-qa';
  }

  async callApi(prompt) {
    if (prompt.includes('10 days')) {
      return { output: 'No, refunds are only allowed within 7 days.' };
    }
    return { output: 'Yes, you can refund within 7 days.' };
  }
};