// 13.1 原理版：三条规则逐步升级，展示「朴素匹配 → 先解码 → 再看上下文」。
// 这个程序只用 Go 标准库，不依赖任何 WAF；它是机制的最小模型，不是生产规则。
package main

import (
	"fmt"
	"html"
	"net/url"
	"strings"
)

type request struct {
	id   string
	raw  string
	want string // benign 或 attack
}

// naive 是原稿里的三条朴素规则：见 '、<script、../ 就拦。
func naive(s string) bool {
	return strings.Contains(s, "'") ||
		strings.Contains(s, "<script") ||
		strings.Contains(s, "../")
}

// normalize 先做一次 URL 解码，再做一次 HTML 实体解码，最后转小写。
// 真实 WAF 会按内容类型做更多次、更严格的规范化；这里只演示「先解码再匹配」。
func normalize(s string) string {
	decoded, err := url.QueryUnescape(s)
	if err != nil {
		decoded = s
	}
	return strings.ToLower(html.UnescapeString(decoded))
}

// contextual 在规范化之后看上下文：标签和目录穿越直接拦，
// 单引号只有在和 SQL 关键字一起出现时才算可疑。
func contextual(n string) bool {
	if strings.Contains(n, "<script") || strings.Contains(n, "../") {
		return true
	}
	return strings.Contains(n, "'") &&
		(strings.Contains(n, " or ") || strings.Contains(n, "union") || strings.Contains(n, "--"))
}

func verdict(blocked bool) string {
	if blocked {
		return "BLOCK"
	}
	return "ALLOW"
}

type score struct{ tp, fp, fn, tn int }

func main() {
	reqs := []request{
		{"B1", "/search?q=O'Reilly", "benign"},
		{"B2", "/item?id=42", "benign"},
		{"B3", "/search?q=hello%20world", "benign"},
		{"B4", "/static/css/app.css", "benign"},
		{"A1", "/p?q=%3Cscript%3Ealert(1)%3C/script%3E", "attack"},
		{"A2", "/item?id=1' OR 1=1", "attack"},
		{"A3", "/files?name=../../etc/passwd", "attack"},
		{"A4", "/p?q=<ScRiPt>alert(1)</ScRiPt>", "attack"},
	}

	for _, r := range reqs {
		n := normalize(r.raw)
		fmt.Printf("id=%s naive=%s decode=%s context=%s want=%s\n",
			r.id, verdict(naive(r.raw)), verdict(naive(n)), verdict(contextual(n)), r.want)
	}

	rules := []struct {
		name  string
		block func(string) bool
	}{
		{"naive", func(raw string) bool { return naive(raw) }},
		{"decode", func(raw string) bool { return naive(normalize(raw)) }},
		{"context", func(raw string) bool { return contextual(normalize(raw)) }},
	}
	for _, rule := range rules {
		var s score
		for _, r := range reqs {
			blocked := rule.block(r.raw)
			switch {
			case r.want == "attack" && blocked:
				s.tp++
			case r.want == "attack" && !blocked:
				s.fn++
			case r.want == "benign" && blocked:
				s.fp++
			default:
				s.tn++
			}
		}
		fmt.Printf("%-7s TP=%d FP=%d FN=%d TN=%d\n", rule.name, s.tp, s.fp, s.fn, s.tn)
	}
}
