// 原理版：把一段代码里的“野生别名”扫出来，说明通用语言漂移是怎么发生的。
// 跑法：GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// canonical：本上下文认可的规范术语
var canonical = map[string]string{
	"customer":    "客户（下单主体）",
	"product":     "商品（可售单元）",
	"submitOrder": "提交订单",
}

// banned：野生别名 -> 规范术语（这一列才是术语表的资产）
var banned = map[string]string{
	"member":      "customer",
	"user":        "customer",
	"account":     "customer",
	"acct":        "customer",
	"goods":       "product",
	"item":        "product",
	"placeOrder":  "submitOrder",
	"createOrder": "submitOrder",
}

// snippet 是一段待巡检的代码（真实项目里换成文件扫描）
const snippet = `func (s *Service) PlaceOrder(userID string, goodsID string) error {
	member := s.repo.FindUser(userID)
	acct := s.wallet.Load(member.AccountID)
	item := s.catalog.Get(goodsID)
	if item == nil {
		return ErrGoodsNotFound
	}
	return s.order.CreateOrder(member, item, acct)
}`

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// norm 把标识符压成可比较的形式：小写 + 只保留字母
func norm(id string) string {
	var b strings.Builder
	for _, r := range id {
		if unicode.IsLetter(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// words 把 camelCase / snake_case 拆成小写单词
func words(id string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for i, r := range id {
		switch {
		case r == '_' || unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r):
			if i > 0 {
				flush()
			}
			cur.WriteRune(unicode.ToLower(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

// bannedNorm 把禁用词也规范化，否则 PlaceOrder 永远匹配不上 placeOrder
var bannedNorm = func() map[string]string {
	m := map[string]string{}
	for k, v := range banned {
		m[norm(k)] = v
	}
	return m
}()

// match 先比整个标识符（PlaceOrder），再比拆出来的词（userID -> user）
func match(id string) string {
	if t, ok := bannedNorm[norm(id)]; ok {
		return t
	}
	for _, w := range words(id) {
		if len(w) < 3 {
			continue
		}
		if t, ok := bannedNorm[w]; ok {
			return t
		}
	}
	return ""
}

type hit struct {
	line, count int
	who, target string
}

func main() {
	var found []*hit       // 用切片保序，避免 map 遍历随机
	idx := map[string]*hit{}

	for ln, line := range strings.Split(snippet, "\n") {
		for _, id := range identRe.FindAllString(line, -1) {
			target := match(id)
			if target == "" {
				continue
			}
			if h, ok := idx[id]; ok {
				h.count++
				continue
			}
			h := &hit{line: ln + 1, count: 1, who: id, target: target}
			idx[id] = h
			found = append(found, h)
		}
	}

	fmt.Println("=== 术语巡检：同一个概念被叫成了几个名字 ===")
	fmt.Printf("%-4s %-14s %-12s %-4s %s\n", "行", "标识符", "规范术语", "出现", "含义")
	concepts := map[string]bool{}
	hits := 0
	for _, h := range found {
		concepts[h.target] = true
		hits += h.count
		fmt.Printf("%-4d %-14s %-12s %-4d %s\n", h.line, h.who, h.target, h.count, canonical[h.target])
	}
	fmt.Printf("\n违规名字 %d 个，共出现 %d 次，涉及 %d 个概念\n", len(found), hits, len(concepts))
	fmt.Println("→ 每多一个名字，改名时就要多改一处；漏改一处就是线上 bug")
}
