// 实测 G：language.Matcher 的「置信度」和「谁把谁顶掉」。
// 这一条是 72.1 里最反直觉的行为：同一条头，多带一个 zh;q=0.8，繁体用户就掉进简体包。
package main

import (
	"fmt"

	"golang.org/x/text/language"
)

var supported = []language.Tag{
	language.MustParse("en"), language.MustParse("zh-Hans"), language.MustParse("zh-Hant"),
	language.MustParse("sr-Latn"), language.MustParse("es-419"), language.MustParse("de"),
	language.MustParse("fr"), language.MustParse("ja"), language.MustParse("ko"),
	language.MustParse("ru"), language.MustParse("ar"), language.MustParse("pl"),
	language.MustParse("pt-BR"),
}

var headers = []string{
	"zh-Hant-HK",               // 单个 tag：按文字匹配，正确
	"zh-Hant-HK,zh;q=0.8",      // 浏览器最常见的追加写法
	"zh-TW,zh;q=0.8",           // 台湾：zh-TW 的 likely script 就是 Hant
	"zh-CN,zh;q=0.9,en;q=0.8",  // 大陆
	"sr-Cyrl-RS",               // 语言对、文字错
	"pt-PT",                    // 葡萄牙葡语，我们只有巴西包
	"es-ES,es;q=0.9",           // 欧洲西语，我们只有拉美包
	"en-US;q=0,fr;q=0.9",       // q=0 是明确拒绝
	"xx-YY,zh-Hans;q=0.5",      // 非法语言段 + 合法备选
}

func main() {
	m := language.NewMatcher(supported)
	fmt.Println("## 朴素写法：matcher.Match(tags...) 一次判完")
	fmt.Println("header\tparsed\tq\tmatched\tidx\tconfidence\tsupported[idx]")
	for _, h := range headers {
		tags, q, _ := language.ParseAcceptLanguage(h)
		got, idx, conf := m.Match(tags...)
		fmt.Printf("%q\t%v\t%v\t%v\t%d\t%v\t%v\n", h, tags, q, got, idx, conf, supported[idx])
	}

	fmt.Println("\n## 修法：逐条 Match，只认 Exact / High；都不认就回落默认包")
	for _, h := range headers {
		tags, _, _ := language.ParseAcceptLanguage(h)
		id, conf := pick(m, tags)
		fmt.Printf("%q\t-> %s (置信度 %v)\n", h, id, conf)
	}
}

// pick 的关键：一条头里的多个 tag 不能一起丢给 Match —— 它会挑「置信度最高的那条」，
// 而不是「客户端最想要的那条」。逐条判，才有机会在文字不匹配时说不。
func pick(m language.Matcher, tags []language.Tag) (string, language.Confidence) {
	if len(tags) == 0 {
		return "en", language.No
	}
	for _, t := range tags {
		_, idx, conf := m.Match(t)
		if conf >= language.High {
			return supported[idx].String(), conf
		}
	}
	return "en", language.No // 文字对不上就退回默认语言，别把拉丁字母塞给西里尔用户
}