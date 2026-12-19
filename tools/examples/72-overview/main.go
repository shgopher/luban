// 第 72 章概论的「四笔账」：把 72.1–72.5 各节的同一组输入搬进一个程序，一行一笔。
// 只用标准库；不联网、不读文件、不取当前时间，所以同一份代码在任何机器上打印同一组数。
package main

import (
	"fmt"
	"time"
	_ "time/tzdata" // 把 IANA 时区库编进二进制：镜像里没有 /usr/share/zoneinfo 也能 LoadLocation
	"unicode/utf8"
)

func main() {
	fmt.Println("第 72 章 国际化与多地域 · 四笔账（与 72.1–72.5 各节的原理版同一组输入）")
	fmt.Println()
	fmt.Println("[1] " + account1Locale())
	fmt.Println("[2] " + account2Zone())
	fmt.Println("[3] " + account3Money())
	fmt.Println("[4] " + account4Region())
	fmt.Println()
	fmt.Println("四行连起来读：一条请求先过语言、再过时间、再过金额、最后过地域，每过一次边界都要有一次显式转换。")
}

// pseudo 与 72.1 的伪本地化同一份实现：外面套 [!! !!] 暴露截断，把字母换成重音字母暴露编码与字体。
func pseudo(s string) string {
	rep := map[rune]rune{'a': 'á', 'e': 'é', 'i': 'í', 'o': 'ó', 'u': 'ú', 'c': 'ç', 'n': 'ñ', 's': 'š', 'y': 'ý'}
	out := make([]rune, 0, len(s)+8)
	for _, r := range s {
		if x, ok := rep[r]; ok {
			out = append(out, x)
			continue
		}
		out = append(out, r)
	}
	return "[!! " + string(out) + " !!]"
}

// 账 1：同一个文案，字节和 rune 两个口径各涨多少；一个家庭 emoji 又有几种「长度」。
func account1Locale() string {
	base := "Saved 3 files to your library. Open the folder to review them."
	p := pseudo(base)
	br, pr := utf8.RuneCountInString(base), utf8.RuneCountInString(p)
	fam := "👨‍👩‍👧‍👦" // 四个大人像 + 三个 ZWJ（零宽连接符）
	return fmt.Sprintf("多语言：伪本地化 %d rune/%d 字节 → %d rune/%d 字节，rune +%.2f%%、字节 +%.2f%%；家庭 emoji %d 字节 / %d 码位（1 个字素，见 72.1）",
		br, len(base), pr, len(p),
		float64(pr-br)*100/float64(br), float64(len(p)-len(base))*100/float64(len(base)),
		len(fam), utf8.RuneCountInString(fam))
}

// 账 2：一年里两个「不是 24 小时」的天，以及同一句不带偏移的字面量在三个会话时区落成几个瞬时。
func account2Zone() string {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		return "多时区：加载 America/New_York 失败：" + err.Error()
	}
	sh, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return "多时区：加载 Asia/Shanghai 失败：" + err.Error()
	}
	dayLen := func(y int, m time.Month, d int) time.Duration {
		start := time.Date(y, m, d, 0, 0, 0, 0, ny)
		return start.AddDate(0, 0, 1).Sub(start)
	}
	spring, fall := dayLen(2026, 3, 8), dayLen(2026, 11, 1)

	// 同一句字面量（不带偏移），分别在三个会话时区解析：这就是 72.2 里 PG 那张表的最小复现。
	const lit = "2026-01-15 09:00:00"
	stamp := func(loc *time.Location) string {
		t, err := time.ParseInLocation("2006-01-02 15:04:05", lit, loc)
		if err != nil {
			return "解析失败"
		}
		return t.UTC().Format("15:04Z")
	}
	return fmt.Sprintf("多时区：纽约 2026-03-08 是 %.0f h、2026-11-01 是 %.0f h；字面量 %q 在 UTC/纽约/上海三个会话落成 %s / %s / %s",
		spring.Hours(), fall.Hours(), lit, stamp(time.UTC), stamp(ny), stamp(sh))
}

// 账 3：同一个 1.005 元的两种舍入口径，以及同一笔 100 万日元跨一个周末的美元差。
func account3Money() string {
	x := 1.005                         // float64 里最接近 1.005 的那个值
	minor := int64(x*100 + 0.5)        // 按最小单位（分）存，再做一次 half-up
	fri, mon := 159.998190, 159.596877 // 2026-11-13 / 11-16 的 USD/JPY（ECB 参考价）
	const jpy = 1000000.0              // 100 万日元订单
	dFri, dMon := jpy/fri, jpy/mon     // 折成美元
	return fmt.Sprintf("多币种：1.005 元 ×100 = %.17f，按分 half-up 得 %.2f 元；100 万 JPY 周五 %.4f USD、周一 %.4f USD，跨周末差 %.4f USD；CNY/JPY/KWD 的 exponent 是 2/0/3",
		x*100, float64(minor)/100, dFri, dMon, dMon-dFri)
}

// 账 4：光速给的 RTT 下限，与一条 86 ms 链路上「单程可见窗口」和「监控口径」的倍数关系。
func account4Region() string {
	const c = 2.0e5                                                // 光纤中的光速约 2.0×10^5 km/s
	lower := func(km float64) float64 { return 2 * km / c * 1000 } // 往返回下限，单位 ms
	const rtt, window, lag = 86.0, 42.5, 80.5                      // 86 ms 模拟链路；实测可见窗口 p50；面板 replay_lag
	return fmt.Sprintf("多地域：3806 km 的 RTT 下限 %.2f ms、5300 km 的 %.2f ms；86 ms 链路的单程 %.1f ms，实测可见窗口 p50 %.1f ms（约半个往返），监控 replay_lag %.2f ms = 窗口的 %.2f 倍",
		lower(3806), lower(5300), rtt/2, window, lag, lag/window)
}
