export const metadata = { title: 's731 四种渲染模式' };

export default function RootLayout({ children }) {
  return (
    <html lang="zh-CN">
      <body style={{ font: '14px/1.5 sans-serif', margin: 16 }}>{children}</body>
    </html>
  );
}