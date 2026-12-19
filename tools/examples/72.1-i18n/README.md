# 72.1-i18n：多语言与本地化

[72.1 多语言与本地化](../../../v2/L4-组件与技术/72-国际化与多地域/72.1-多语言与本地化.md) 的配套代码（Go + 一点点 Node 做交叉验证）。

## 跑法

Go 侧（原理版 `principle` 只用标准库；其余命令依赖 `golang.org/x/text v0.31.0` 与 `rivo/uniseg v0.4.7`）：

```bash
cd tools/examples/72.1-i18n/code
go mod download
go run ./cmd/principle     # 原理版：只用标准库，协商 + 复数 + 渲染
go run ./cmd/matchconf     # 匹配置信度：同一条头换个写法为什么落到别的包
go run ./cmd/negotiate     # 18 个真实头 -> 9 个内容包
go run ./cmd/plural        # 10 语言 × 9 数字 = 90 格复数类别
go run ./cmd/formatnum     # 数字分组与小数点（6 个 locale）
go run ./cmd/collation     # 12 个名字在 en/de/sv 下的顺序
go run ./cmd/length        # 字节 / rune / 字素 / 显示格 四种口径
go run ./cmd/grapheme      # 字素簇计数
go run ./cmd/bidi          # RTL 段落的 run 切分（不做像素渲染）
```

生产版（真实 HTTP 头，curl 可复现）：

```bash
cd tools/examples/72.1-i18n/code
go run ./cmd/serve &       # 听 :8080
curl -s -H 'Accept-Language: zh-Hant-HK,zh;q=0.8' 'http://127.0.0.1:8080/msg?n=3'
curl -s 'http://127.0.0.1:8080/msg-naive?lang=sr-Cyrl-RS&n=3'   # 反面写法，对照用
curl -s 'http://127.0.0.1:8080/len?s=👨‍👩‍👧‍👦'
```

ICU 交叉验证（alpine 的 `nodejs` 是 small-icu，必须补 `icu-data-full`，否则数字/排序静默回退 en-US）：

```bash
docker run --rm --sysctl net.ipv6.conf.all.disable_ipv6=1 -v "$PWD/..:/w" -w /w/code alpine:3.20 \
  sh -c 'apk add --no-cache nodejs icu-data-full >/dev/null && node -v && node node/plural.js'
```

## 真实输出（`raw/`）

| 文件 | 内容 | 谁跑的 |
|---|---|---|
| `i18n-env.txt` | Go 版本与架构 | Docker `golang:1.27.1-bookworm` / linux/arm64 |
| `a-negotiate.txt` | 18 个头 → 12 种 tag → 9 个包 | `cmd/negotiate` |
| `b-plural-go.tsv` / `plural-node.txt` / `b-plural-compare.txt` | 90 格复数，两栈对比 | `cmd/plural` + `node/plural.js` |
| `c-number-go.tsv` / `format-node.txt` | 18 格数字 + 日期样式，13 一致 5 差异 | `cmd/formatnum` + `node/format.js` |
| `d-collate-go.tsv` / `collate-node.txt` | 12 个名字三种顺序，两栈 3/3 一致 | `cmd/collation` + `node/collate.js` |
| `e-length.txt` | 伪本地化膨胀 +48.39% 字节 / +12.90% rune；四种长度口径 | `cmd/length` |
| `e-grapheme-go.tsv` / `segment-node.txt` | 8 个字素计数，两栈 8/8 一致 | `cmd/grapheme` + `node/segment.js` |
| `f-bidi.txt` | RTL 段落 run 切分（`[3 2 1 0]`） | `cmd/bidi` |
| `g-matchconf.txt` | 置信度表：`sr-Cyrl-RS` → `Low`；`zh-Hant-HK,zh;q=0.8` → `zh-Hans` | `cmd/matchconf` |
| `principle.txt` | 原理版的三个步骤输出 | `cmd/principle` |
| `serve.txt` | 修复版 vs 朴素版的 curl 回显、响应头、`/len` | `cmd/serve` |

## 会漂的数

- `b-plural-compare.txt` 的 90/90 依赖两侧的 CLDR 版本：Go 侧是 `x/text v0.31.0` 内置数据，Node 侧是镜像里的 `icu-data-full`（ICU 74.2 / CLDR 44.1）。换镜像标签或升级 `x/text`，这个 90 要重数。
- `c-number-go.tsv` 的 fr-FR 分组符是 `U+00A0`，Node 侧是 `U+202F`；哪一边先跟 CLDR 对齐，18 格里的差异数就会变。
- `e-length.txt` 的显示宽度依赖 `uniseg` 版本（v0.4.7）与 East Asian Width 数据；emoji 序列的宽度定义每年都可能微调。
- `serve.txt` 里的 `-u-rg-hkzzzz` 是 `x/text` 给地区补的扩展，换版本可能换个写法；判据是「取支持列表下标」，不是比对这串字符。
- `f-bidi.txt` 只做逻辑层 run 切分，**不做像素渲染**；真机 RTL 截图仍未验证（缺 iOS/Android/浏览器环境）。
- `node-debug.txt` 是只装 `nodejs`、没装 `icu-data-full` 时的回显，用来演示「不报错但全回退英文」；里面的 `de= 1,234,567.891` 就是英语分组符。