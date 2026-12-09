// 45.1 倒排索引与分词：原理层演示（无外部依赖）
//
// 跑法：go run .
//
// 它做四件事：
//  1. 用三种切法（单字 / 二元 / 词典最长匹配）给同一批文档建倒排，打印词表大小与倒排项数；
//  2. 用“取交集”实现 AND 查询，对三种切法各跑一次；
//  3. 用位置信息实现短语查询，展示“词都出现但不相邻”的文档为什么被过滤掉；
//  4. 把 docID 列表做差值 + varint 编码，量一下压缩前后的字节数。
package main

import (
	"fmt"
	"sort"
	"strings"
)

var docs = []string{
	"手机维修换屏幕",
	"手机屏幕保护膜",
	"笔记本电脑维修",
	"屏幕清洁剂手机适用",
	"手机电池更换",
}

// ---------- 三种切法 ----------

// 单字切分：一个汉字一个 term。英文/数字按空白先切开，再逐字符处理。
func unigram(s string) []string {
	var out []string
	for _, field := range strings.Fields(s) { // 按空白切，中文没有空白，整句一段
		for _, r := range field {
			out = append(out, string(r))
		}
	}
	return out
}

// 二元切分：相邻两个字组成一个 term，窗口滑动一位。
func bigram(s string) []string {
	rs := []rune(strings.ReplaceAll(s, " ", ""))
	var out []string
	for i := 0; i+1 < len(rs); i++ {
		out = append(out, string(rs[i:i+2]))
	}
	return out
}

// 词典分词：正向最长匹配。i 位置先试最长的词，试不到就退一个字，再不行就把这个字单独吐出去。
var dict = []string{"手机", "维修", "屏幕", "保护膜", "笔记本", "电脑", "清洁剂", "电池", "更换", "适用", "换"}

func dictTokenize(s string) []string {
	rs := []rune(strings.ReplaceAll(s, " ", ""))
	maxLen := 0
	for _, w := range dict {
		if n := len([]rune(w)); n > maxLen {
			maxLen = n
		}
	}
	var out []string
	for i := 0; i < len(rs); {
		matched := ""
		for l := maxLen; l >= 1; l-- { // 从长到短试，命中即停 —— 这就是“最长匹配”
			if i+l > len(rs) {
				continue
			}
			cand := string(rs[i : i+l])
			if inDict(cand) {
				matched = cand
				break
			}
		}
		if matched == "" { // 词表里没有：单字兜底，否则这一位会死循环
			matched = string(rs[i])
		}
		out = append(out, matched)
		i += len([]rune(matched))
	}
	return out
}

func inDict(w string) bool {
	for _, d := range dict {
		if d == w {
			return true
		}
	}
	return false
}

// ---------- 倒排结构 ----------

// posting 是倒排列表里的一行：这篇文档里，这个词出现了几次、在第几个 term 位置。
type posting struct {
	DocID int
	TF    int
	Pos   []int
}

type Index struct {
	Postings map[string][]posting // 词 → 倒排列表（按 DocID 升序）
	Terms    []string             // 排好序的词表，等价于 Lucene 的 term dictionary
	Tokens   int                  // 总 term 数（含重复），用来算倒排项
}

func buildIndex(docs []string, tok func(string) []string) *Index {
	idx := &Index{Postings: map[string][]posting{}}
	for docID, d := range docs {
		for pos, term := range tok(d) {
			idx.Tokens++
			ps := idx.Postings[term]
			if n := len(ps); n > 0 && ps[n-1].DocID == docID {
				ps[n-1].TF++
				ps[n-1].Pos = append(ps[n-1].Pos, pos)
				continue
			}
			idx.Postings[term] = append(ps, posting{DocID: docID, TF: 1, Pos: []int{pos}})
		}
	}
	for t := range idx.Postings {
		idx.Terms = append(idx.Terms, t)
	}
	sort.Strings(idx.Terms)
	return idx
}

// ---------- 查询：AND 与短语 ----------

// andSearch：把每个查询词的 docID 列表两两取交集。
// 注意先去重查询词——“手机 手机”必须等价于“手机”，否则计数会把一次出现算成两次。
func andSearch(idx *Index, query []string) []int {
	terms := dedup(query)
	if len(terms) == 0 {
		return nil
	}
	cur := docIDs(idx.Postings[terms[0]])
	for _, t := range terms[1:] {
		cur = intersect(cur, docIDs(idx.Postings[t]))
		if len(cur) == 0 {
			return nil
		}
	}
	return cur
}

// phraseSearch：除了“两个词都出现”，还要求位置差 1 且顺序一致。
func phraseSearch(idx *Index, query []string) []int {
	terms := dedup(query)
	if len(terms) < 2 {
		return andSearch(idx, terms)
	}
	first := idx.Postings[terms[0]]
	var out []int
	for _, p := range first {
		if _, ok := matchChain(idx, terms, 1, p.DocID, p.Pos); ok {
			out = append(out, p.DocID)
		}
	}
	return out
}

// matchChain：从第 i 个词开始，在同一个文档里找“紧随上一个词”的位置。
// docID 必须一路带着走：不同文档的位置互不相干，混着看就会误命中。
func matchChain(idx *Index, terms []string, i, docID int, prevPos []int) ([]int, bool) {
	if i == len(terms) {
		return prevPos, true
	}
	ps := postingsOf(idx, terms[i], docID)
	if len(ps.Pos) == 0 {
		return nil, false
	}
	var next []int
	for _, pos := range prevPos {
		if hasInt(ps.Pos, pos+1) {
			next = append(next, pos+1)
		}
	}
	if len(next) == 0 {
		return nil, false
	}
	return matchChain(idx, terms, i+1, docID, next)
}

func postingsOf(idx *Index, term string, docID int) posting {
	for _, p := range idx.Postings[term] {
		if p.DocID == docID {
			return p
		}
	}
	return posting{}
}

func intersect(a, b []int) []int {
	var out []int
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return out
}

func docIDs(ps []posting) []int {
	out := make([]int, len(ps))
	for i, p := range ps {
		out[i] = p.DocID
	}
	return out
}

func hasInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func dedup(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// ---------- docID 差值 + varint ----------

// deltaVarint：倒排列表里的 docID 递增，存“和上一个的差”通常只要 1 字节。
func deltaVarint(ids []int) ([]int, int) {
	var deltas []int
	prev := 0
	for _, id := range ids {
		deltas = append(deltas, id-prev)
		prev = id
	}
	bytes := 0
	for _, d := range deltas {
		for v := d; ; v >>= 7 { // 每 7 位一组，最高位表示“还有下一个字节”
			bytes++
			if v < 128 {
				break
			}
		}
	}
	return deltas, bytes
}

// varintBytes：只算字节数，不做真实字节拼装（长度为 0 的列表不占位）。
func varintBytes(deltas []int) int {
	bytes := 0
	for _, d := range deltas {
		for v := d; ; v >>= 7 {
			bytes++
			if v < 128 {
				break
			}
		}
	}
	return bytes
}

// ---------- 输出 ----------

func tokNames() []struct {
	name string
	tok  func(string) []string
} {
	return []struct {
		name string
		tok  func(string) []string
	}{
		{"单字", unigram},
		{"二元", bigram},
		{"词典", dictTokenize},
	}
}

func main() {
	fmt.Println("== 语料 ==")
	for i, d := range docs {
		fmt.Printf("doc%d %s\n", i, d)
	}

	fmt.Println("\n== 三种切法的切分结果（doc0 = 手机维修换屏幕）==")
	for _, t := range tokNames() {
		fmt.Printf("%-6s %v\n", t.name, t.tok(docs[0]))
	}

	fmt.Println("\n== 词表大小与倒排项 ==")
	fmt.Printf("%-6s %-10s %-10s %-10s\n", "切法", "词表(term)", "倒排项", "总term数")
	indexes := map[string]*Index{}
	for _, t := range tokNames() {
		idx := buildIndex(docs, t.tok)
		indexes[t.name] = idx
		fmt.Printf("%-6s %-10d %-10d %-10d\n", t.name, len(idx.Terms), idx.Tokens, idx.Tokens)
	}

	fmt.Println("\n== 词表（词典）内容 ==")
	for _, t := range tokNames() {
		fmt.Printf("%-6s %v\n", t.name, indexes[t.name].Terms)
	}

	q := "手机 屏幕"
	fmt.Printf("\n== AND 查询 %q ==\n", q)
	for _, t := range tokNames() {
		idx := indexes[t.name]
		hits := andSearch(idx, t.tok(q))
		fmt.Printf("%-6s 命中 %d 条：%s\n", t.name, len(hits), fmtDocs(hits))
	}

	fmt.Println("\n== 位置信息：doc0 的倒排列表 ==")
	idx0 := indexes["词典"]
	for _, term := range []string{"手机", "维修", "屏幕"} {
		for _, p := range idx0.Postings[term] {
			if p.DocID == 0 {
				fmt.Printf("%-4s → doc%d tf=%d positions=%v\n", term, p.DocID, p.TF, p.Pos)
			}
		}
	}

	fmt.Println("\n== 短语查询 \"手机 屏幕\"（要求相邻且顺序一致）==")
	for _, t := range tokNames() {
		idx := indexes[t.name]
		hits := phraseSearch(idx, t.tok(q))
		fmt.Printf("%-6s 命中 %d 条：%s\n", t.name, len(hits), fmtDocs(hits))
	}

	fmt.Println("\n== docID 差值 + varint：整个词表的倒排项压缩 ==")
	for _, t := range tokNames() {
		idx := indexes[t.name]
		var ids, deltas []int
		bytes := 0
		for _, term := range idx.Terms { // 每个词的列表独立编码：docID 只在列表内部递增
			list := docIDs(idx.Postings[term])
			ids = append(ids, list...)
			d, _ := deltaVarint(list)
			deltas = append(deltas, d...)
			bytes += varintBytes(d)
		}
		fmt.Printf("%-6s docID 原样 %d 个整数 = %d 字节；前几个差值 %v；varint 后 %d 字节\n",
			t.name, len(ids), len(ids)*4, head(deltas, 8), bytes)
	}
}

func fmtDocs(ids []int) string {
	if len(ids) == 0 {
		return "（无）"
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("[%d]%s", id, docs[id])
	}
	return strings.Join(parts, " ")
}

func head(xs []int, n int) []int {
	if len(xs) <= n {
		return xs
	}
	return xs[:n]
}
