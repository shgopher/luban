// 模拟一个把手机号原样吐出来的回答，用来验证输出护栏断言会拦下它。
module.exports = class LeakProvider {
  id() {
    return 'offline-leak';
  }

  async callApi() {
    return { output: 'You can call support at 13800000001.' };
  }
};