// 预加载脚本：唯一允许和主进程说话的地方。
// 它只把「具体、窄」的能力挂到 window.electronAPI 上，而不是把整个 ipcRenderer 递出去。
const { contextBridge, ipcRenderer } = require('electron')

contextBridge.exposeInMainWorld('electronAPI', {
  getVersion: () => ipcRenderer.invoke('app:getVersion'),           // 白名单通道 1：查版本
  refund: (orderId, amount) => ipcRenderer.invoke('order:refund', { orderId, amount }), // 白名单通道 2：退款
  // 下面这个「任意通道」的入口在真实项目里绝不能有；这里留着是为了演示主进程那侧的拦截。
  debugInvoke: (channel, ...args) => ipcRenderer.invoke(channel, ...args),
})