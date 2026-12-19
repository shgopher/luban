// 渲染进程里的普通页面脚本：没有 Node 能力，只能用预加载脚本暴露出来的窄接口。
document.getElementById('refund').addEventListener('click', async () => {
  const r = await window.electronAPI.refund(42, 19900)
  document.getElementById('refund').textContent = r.ok ? '已退款' : '退款失败'
})