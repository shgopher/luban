// 生产版：真实库（golang.org/x/text + rivo/uniseg）+ 真实 HTTP 头，curl 就能复现。
// 和原理版只差两处：协商交给 language.Matcher，复数交给 CLDR 规则表。
// 这两处正好是「库的默认行为和业务期望不一样」的地方，所以必须真跑一遍。
package main

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// 内容包 = 稳定 id + 一个 tag。id 是缓存键、埋点、计费用的身份，不能取 matcher 返回的 tag：
// 那个 tag 会带上 -u-rg- 地区扩展，同一个包能变出好几个字符串。
var bundles = []struct {
	id  string
	tag language.Tag
}{
	{"en", language.MustParse("en")},
	{"zh-Hans", language.MustParse("zh-Hans")},
	{"zh-Hant", language.MustParse("zh-Hant")},
	{"sr-Latn", language.MustParse("sr-Latn")},
	{"es-419", language.MustParse("es-419")}, // 拉美西语没有单一国家码，地区段在这里是身份
	{"de", language.MustParse("de")},
	{"fr", language.MustParse("fr")},
	{"ja", language.MustParse("ja")},
	{"ko", language.MustParse("ko")},
	{"ru", language.MustParse("ru")},
	{"ar", language.MustParse("ar")},
	{"pl", language.MustParse("pl")},
	{"pt-BR", language.MustParse("pt-BR")}, // 巴西葡语与 pt-PT 用词不同，地区进身份
}

var matcher = func() language.Matcher {
	tags := make([]language.Tag, 0, len(bundles))
	for _, b := range bundles {
		tags = append(tags, b.tag)
	}
	return language.NewMatcher(tags)
}()

// 形态表：类别 -> 模板。键用 plural.Form 枚举，不是字符串，编译期就能挡住拼错的类别。
var forms = map[string]map[plural.Form]string{
	"ru":      {plural.One: "удалён %d файл", plural.Few: "удалено %d файла", plural.Many: "удалено %d файлов", plural.Other: "удалено %d файла"},
	"en":      {plural.One: "%d file deleted", plural.Other: "%d files deleted"},
	"zh-Hans": {plural.Other: "已删除 %d 个文件"},
	"zh-Hant": {plural.Other: "已刪除 %d 個檔案"},
	"ar": {plural.Zero: "لم يُحذف أي ملف", plural.One: "حُذف ملف واحد", plural.Two: "حُذف ملفان",
		plural.Few: "حُذفت %d ملفات", plural.Many: "حُذف %d ملفًا", plural.Other: "حُذف %d ملف"},
}

// CLDR 的类别是枚举，不是字符串；打日志、埋点时要自己给名字。
var formName = map[plural.Form]string{
	plural.Zero: "zero", plural.One: "one", plural.Two: "two",
	plural.Few: "few", plural.Many: "many", plural.Other: "other",
}

func msg(w http.ResponseWriter, r *http.Request) {
	serveMsg(w, r, true)
}

// msgNaive 是反面写法：把整条头的所有 tag 一次性丢给 Match。
// 留着它是为了让你在同一台服务上用两条命令看到差别，而不是听我说「有风险」。
func msgNaive(w http.ResponseWriter, r *http.Request) {
	serveMsg(w, r, false)
}

func serveMsg(w http.ResponseWriter, r *http.Request, fixed bool) {
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	// 头的优先级：显式 ?lang=（便于复现）> Accept-Language。
	raw := r.URL.Query().Get("lang")
	if raw == "" {
		raw = r.Header.Get("Accept-Language")
	}
	tags, _, err := language.ParseAcceptLanguage(raw) // 解析失败只返回空列表，不报错：这就是「静默兜底」
	if err != nil || len(tags) == 0 {
		log.Printf("negotiate: 整条头被丢弃 raw=%q err=%v", raw, err)
		tags = []language.Tag{language.English}
	}

	var got language.Tag
	var idx int
	if fixed {
		got, idx = pickTag(tags)
	} else {
		got, idx, _ = matcher.Match(tags...) // 朴素写法：挑置信度最高的那条，而不是客户端最想要的那条
	}
	id := bundles[idx].id // 取支持列表下标，不取 got
	form := plural.Cardinal.MatchPlural(got, n, 0, 0, 0, 0)
	p := message.NewPrinter(got) // 数字按 locale 渲染：ar 会出阿拉伯-印度数字
	tmpl := forms[id][form]
	if tmpl == "" {
		tmpl = forms["en"][plural.Other]
	}
	text := tmpl
	if strings.Contains(tmpl, "%d") {
		text = p.Sprintf(tmpl, n)
	}
	w.Header().Set("Content-Language", id)
	w.Header().Set("X-Locale", id) // 网关归一化后的缓存键，CDN 只看它
	w.Header().Set("Vary", "Accept-Language")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	fmt.Fprintf(w, `{"bundle":%q,"matched_tag":%q,"category":%q,"text":%q}`+"\n",
		id, got.String(), formName[form], text)
}

// pickTag 逐条判，只认 Exact / High：文字不匹配时宁可回落默认语言，也不把拉丁字母塞给西里尔用户。
func pickTag(tags []language.Tag) (language.Tag, int) {
	for _, t := range tags {
		got, idx, conf := matcher.Match(t)
		if conf >= language.High {
			return got, idx
		}
	}
	_, idx, _ := matcher.Match(language.English)
	return language.English, idx
}

// len 把「长度」的四种口径一次说清：字节 / rune / 字素 / 显示格。
func lenOf(w http.ResponseWriter, r *http.Request) {
	s := r.URL.Query().Get("s")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	fmt.Fprintf(w, `{"bytes":%d,"runes":%d,"graphemes":%d,"cells":%d}`+"\n",
		len(s), utf8.RuneCountInString(s), uniseg.GraphemeClusterCount(s), uniseg.StringWidth(s))
}

func main() {
	http.HandleFunc("/msg", msg)
	http.HandleFunc("/msg-naive", msgNaive)
	http.HandleFunc("/len", lenOf)
	names := make([]string, 0, len(bundles))
	for _, b := range bundles {
		names = append(names, b.id)
	}
	log.Printf("listening :8080 bundles=%d %s", len(bundles), strings.Join(names, ","))
	log.Fatal(http.ListenAndServe(":8080", nil))
}