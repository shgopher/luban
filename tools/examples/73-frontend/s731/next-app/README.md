# s731/next-app：Next.js 14.2.3 四路由

对应 [73.1 前端架构](../../../../../v2/L4-组件与技术/73-前端与客户端架构/73.1-前端架构.md) 的「生产版」。四个路由共用同一份 100 条数据，只有渲染模式不同：

| 路由 | 文件 | 模式 | 关键一行 |
|---|---|---|---|
| `/` | `app/page.js` | SSG | 什么都不写，默认构建期渲染 |
| `/isr` | `app/isr/page.js` | ISR（60 s） | `export const revalidate = 60` |
| `/dynamic` | `app/dynamic/page.js` | 逐请求 SSR | `export const dynamic = 'force-dynamic'` |
| `/client` | `app/client/page.js` | CSR 壳 | `'use client'` + `fetch('/api/items')` |

## 跑法

```bash
npm i && npx next build        # 产物自带 server.js（next.config.mjs 里 output:'standalone'）
npx next start -p 3123
```

## 验法（四种模式一条命令分开）

```bash
for r in / /client /isr /dynamic; do
  echo "$r bytes=$(curl -s 127.0.0.1:3123$r | wc -c) has_item=$(curl -s 127.0.0.1:3123$r | grep -c 条目.001)"
  curl -sI 127.0.0.1:3123$r | grep -iE 'cache-control|x-nextjs-cache'
done
```

真实回显见 [../raw/c-next-docker/run.txt](../raw/c-next-docker/run.txt)，构建输出见 [../raw/c-next-docker/build.txt](../raw/c-next-docker/build.txt)。

## 会浮动的数

`Size` / `First Load JS` 与 HTML 字节数会随 Next.js 版本、依赖版本、组件写法微变；`○` / `ƒ` 符号、`Cache-Control` 与 `x-nextjs-cache`、以及「正文里有没有数据」不随环境变——这四条才是判模式的依据。时间戳本身就是每次不同的，别拿来对数。