// 原理版：只用标准库，把「协商 → 复数 → 渲染」三件事自己写一遍。
// 回答两个问题：一条 Accept-Language 头最后落到哪个内容包？数字 5 该用哪一句？
// 刻意不用 x/text：先把机制摊开，生产版再看库替我们做了什么、哪里做得不一样。
package main

import (
	"fmt"
	"strconv"
	"strings"
)

// 内容包只按「语言[-文字]」建：地区不进包名，否则 9 个包会炸成 12+ 个键。
var bundles = []string{"zh-Hans", "zh-Hant", "sr-Latn", "es-419", "ru", "ar", "fr", "pl", "cs", "en"}

// key 把 tag 压成内容包身份：语言 + 4 位文字段（Hans/Hant/Latn/Cyrl），地区丢掉。
func key(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "*" {
		return ""
	}
	segs := strings.Split(tag, "-")
	if len(segs[0]) != 2 {
		return ""
	}
	for _, s := range segs[1:] {
		if len(s) == 4 { // 只有 4 字母那段是文字（hans/hant/latn/cyrl），其余是地区或变体
			return segs[0] + "-" + strings.ToUpper(s[:1]) + s[1:]
		}
	}
	return segs[0]
}

// parse 只做两件事：逗号切项、分号取 q；q=0 是「明确拒绝」，非法 q 当这条坏掉。
func parse(h string) (tags []string, qs []float64) {
	for _, item := range strings.Split(h, ",") {
		f := strings.Split(strings.TrimSpace(item), ";")
		q, bad := 1.0, false
		for _, kv := range f[1:] {
			kv = strings.TrimSpace(kv)
			if !strings.HasPrefix(kv, "q=") {
				continue
			}
			v, err := strconv.ParseFloat(kv[2:], 64)
			if err != nil {
				bad = true
				continue
			}
			q = v
		}
		if bad || q == 0 {
			continue
		}
		k := key(f[0])
		if k == "" { // ";;;" / "*" / 非两字母语言：整条丢掉，交给最后的 en 兜底
			continue
		}
		tags = append(tags, k)
		qs = append(qs, q)
	}
	// 按 q 降序（稳定排序：同 q 保持头的原始顺序，客户端就是靠这个表达偏好）
	for i := 1; i < len(tags); i++ {
		for j := i; j > 0 && qs[j] > qs[j-1]; j-- {
			tags[j], tags[j-1] = tags[j-1], tags[j]
			qs[j], qs[j-1] = qs[j-1], qs[j]
		}
	}
	return tags, qs
}

// match 取第一个能命中的内容包；文字不匹配就退到语言，最后落到 en。
func match(h string) string {
	tags, _ := parse(h)
	for _, t := range tags {
		for _, b := range bundles {
			if t == b {
				return b
			}
		}
		for _, b := range bundles {
			if strings.Split(t, "-")[0] == b {
				return b
			}
		}
	}
	return "en"
}

// cat 是 CLDR 基数规则的 Go 版：判定只看操作数 i（整数位）与 v（可见小数位），不看大小。
func cat(lang string, i, v int) string {
	switch lang {
	case "ru":
		if v != 0 {
			return "other"
		}
		if i%10 == 1 && i%100 != 11 {
			return "one"
		}
		if i%10 >= 2 && i%10 <= 4 && (i%100 < 12 || i%100 > 14) {
			return "few"
		}
		return "many"
	case "ar":
		switch {
		case i == 0 && v == 0:
			return "zero"
		case i == 1 && v == 0:
			return "one"
		case i == 2 && v == 0:
			return "two"
		case i%100 >= 3 && i%100 <= 10:
			return "few"
		case i%100 >= 11:
			return "many"
		}
		return "other"
	case "pl", "cs":
		if v != 0 {
			return "other"
		}
		if i == 1 {
			return "one"
		}
		if i%10 >= 2 && i%10 <= 4 && (i%100 < 12 || i%100 > 14) {
			return "few"
		}
		return "many"
	case "fr":
		if i == 0 || i == 1 { // 法语把 0 和 1 都算 one（含 1.5：整数位是 1）
			return "one"
		}
		return "other"
	case "en":
		if i == 1 && v == 0 {
			return "one"
		}
		return "other"
	}
	return "other" // zh/ja：没有复数变化，永远 other
}

// forms 是「一个 key × 一个类别」的译文表，中文标出它在译什么，真项目里从文件加载。
var forms = map[string]map[string]string{
	"ru": {"one": "%d файл удалён", "few": "%d файла удалено", "many": "%d файлов удалено", "other": "%d файла удалено"},
	"en": {"one": "%d file deleted", "other": "%d files deleted"},
	"zh-Hans": {"other": "已删除 %d 个文件"},
	"ar": {"zero": "لم يُحذف أي ملف", "one": "حُذف ملف واحد", "two": "حُذف ملفان", "few": "حُذفت %d ملفات", "many": "حُذف %d ملفًا", "other": "حُذف %d ملف"},
}

func render(bundle string, n int) string {
	lang := strings.Split(bundle, "-")[0]
	if _, ok := forms[bundle]; !ok {
		bundle = lang
	}
	// 整数一律 v=0；真项目里小数要按「可见小数位」填 v/f，不能传 float。
	c := cat(lang, n, 0)
	if s, ok := forms[bundle][c]; ok {
		if strings.Contains(s, "%d") { // 阿拉伯语的 zero/one/two 句子不含数字，硬套 %d 会打出 %!(EXTRA…)
			return fmt.Sprintf(s, n) + "  [" + bundle + "/" + c + "]"
		}
		return s + "  [" + bundle + "/" + c + "]"
	}
	return fmt.Sprintf("%d", n) + "  [" + bundle + "/" + c + " 缺表，回落 other]"
}

func main() {
	fmt.Println("## 第 1 步：头 -> 内容包（按 q 降序，文字不匹配退语言，最后 en）")
	for _, h := range []string{
		"zh-Hant-HK,zh;q=0.8",
		"zh-TW",
		"zh-CN,zh;q=0.9,en;q=0.8",
		"sr-Cyrl-RS",
		"en-US;q=0,fr;q=0.9",
		"xx-YY,zh-Hans;q=0.5",
		";;;,q=0.9",
	} {
		tags, qs := parse(h)
		fmt.Printf("%q -> tags=%v q=%v -> bundle=%s\n", h, tags, qs, match(h))
	}

	fmt.Println("\n## 第 2 步：数字 -> 复数类别 -> 整句渲染（同一组 n=1,2,5,11,21）")
	for _, ns := range []int{1, 2, 5, 11, 21} {
		fmt.Printf("n=%2d  ru=%-28s en=%s\n", ns, render("ru", ns), render("en", ns))
	}

	fmt.Println("\n## 第 3 步：阿拉伯语六类（0,1,2,3,11,100）")
	for _, n := range []int{0, 1, 2, 3, 11, 100} {
		fmt.Printf("n=%3d  %s\n", n, render("ar", n))
	}
}