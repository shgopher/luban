// 一条查询从输入到结果，中间有三道关：分词决定能找到几条，打分决定谁排第一，
// refresh 决定写完多久能搜到。这段程序把三道关各跑一遍，用同一批 6 条商品标题。
//
// 跑法：cd tools/examples/45-overview && go run .
//
// 这是教学用的最小实现：6 条标题、一份 14 个词的假词典、单机单分片。
// 真实 Elasticsearch 上的分词对比、_explain 拆解、refresh 实测，在 45.1 / 45.2 / 45.3 的生产版里。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
)

var docs = []string{
	"手机维修换屏幕",
	"手机屏幕保护膜",
	"笔记本电脑维修",
	"屏幕清洁剂手机适用",
	"手机电池更换",
	"手机维修 屏幕维修 电池维修 主板维修 摄像头维修 手机屏幕维修教程",
}

// 一份 14 个词的假词典，按长度降序——最长匹配要先试长的。
var words = []string{
	"保护膜", "清洁剂", "摄像头", "笔记本",
	"手机", "屏幕", "电脑", "维修", "电池", "更换", "主板", "教程", "适用", "换",
}

const (
	k1 = 1.2  // BM25 的饱和参数：出现几次之后就不再多加分
	b  = 0.75 // BM25 的长度归一强度：长文档扣多少
)

// whole：整段当一个词，只有空格才切开。等价于「索引期用 whitespace 分词器」。
func whole(s string) []string { return strings.Fields(s) }

// bigram：把相邻两个字两两成组。不加词典，中文也能切出“词感”，但会把词切碎。
func bigram(s string) []string {
	rs := []rune(strip(s))
	if len(rs) < 2 {
		return []string{string(rs)}
	}
	out := make([]string, 0, len(rs)-1)
	for i := 0; i+1 < len(rs); i++ {
		out = append(out, string(rs[i:i+2]))
	}
	return out
}

// dict：从左往右取最长能匹配上的词，匹配不到就单字兜底。
// 词典分词精度最高，但词典得有人养——这是它唯一的成本。
func dict(s string) []string {
	rs := []rune(strip(s))
	var out []string
	for i := 0; i < len(rs); i++ {
		hit := ""
		for _, w := range words {
			wr := []rune(w)
			if i+len(wr) <= len(rs) && string(rs[i:i+len(wr)]) == w {
				hit = w
				break // words 已按长度降序，第一个命中的就是最长的
			}
		}
		if hit == "" {
			hit = string(rs[i]) // 单字兜底：不在词典里的字也进词表
		}
		out = append(out, hit)
		i += len([]rune(hit)) - 1
	}
	return out
}

func strip(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

type posting struct {
	doc int
	tf  int // 这个词在这篇文档里出现几次
}

type index struct {
	post map[string][]posting // 词 → 倒排列表
	lens []int                // 每篇文档切出多少个 term
}

func build(tok func(string) []string) *index {
	ix := &index{post: map[string][]posting{}, lens: make([]int, len(docs))}
	for id, d := range docs {
		toks := tok(d)
		ix.lens[id] = len(toks) // 这篇文档切出多少个 term，BM25 的长度归一要用
		for _, t := range toks {
			ps := ix.post[t]
			if n := len(ps); n > 0 && ps[n-1].doc == id {
				ps[n-1].tf++
			} else {
				ix.post[t] = append(ps, posting{doc: id, tf: 1})
			}
		}
	}
	return ix
}

// matchAll：查询词全部命中才算候选（生产里的 AND 语义；默认 OR 会更吵，45.1 讲过取舍）。
func (ix *index) matchAll(terms []string) []int {
	var out []int
	for id := range docs {
		ok := true
		for _, t := range terms {
			found := false
			for _, p := range ix.post[t] {
				if p.doc == id {
					found = true
					break
				}
			}
			if !found {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, id)
		}
	}
	return out
}

func (ix *index) tf(term string, id int) int {
	for _, p := range ix.post[term] {
		if p.doc == id {
			return p.tf
		}
	}
	return 0
}

// idf 沿用 Lucene 的写法，+1 保证结果不为负。
func (ix *index) idf(term string) float64 {
	n := float64(len(docs))
	df := float64(len(ix.post[term]))
	return math.Log(1 + (n-df+0.5)/(df+0.5))
}

func (ix *index) avgdl() float64 {
	sum := 0
	for _, l := range ix.lens {
		sum += l
	}
	return float64(sum) / float64(len(docs))
}

// 朴素的 TF-IDF：出现几次乘几次，分数随词频线性上涨。
func (ix *index) tfidf(id int, terms []string) float64 {
	var s float64
	for _, t := range terms {
		s += float64(ix.tf(t, id)) * ix.idf(t) // 出现几次乘几次，线性
	}
	return s
}

// BM25：词频换成会饱和的函数，再按文档长度打折。
func (ix *index) bm25(id int, terms []string) float64 {
	avg := ix.avgdl()
	var s float64
	for _, t := range terms {
		tf := float64(ix.tf(t, id))
		if tf == 0 {
			continue
		}
		norm := 1 - b + b*float64(ix.lens[id])/avg // 长度归一：长文档分母变大
		s += ix.idf(t) * (k1 + 1) * tf / (tf + k1*norm)
	}
	return s
}

func main() {
	q := "手机屏幕"

	fmt.Println("查询：" + q + "（同一批 6 条商品标题，下面每一步只换一个变量）")

	// 第 1 关：分词决定词表，词表决定能命中几条。
	fmt.Println("\n① 分词决定命中：同一份数据、同一个查询，只换分词器")
	for _, c := range []struct {
		name string
		tok  func(string) []string
	}{{"dict（词典最长匹配）", dict}, {"bigram（相邻两字一组）", bigram}, {"whole（整段当一个词）", whole}} {
		ix := build(c.tok)
		terms := c.tok(q)
		hits := ix.matchAll(terms)
		fmt.Printf("  %s\n    词表 %d 个 term；查询切出 %v → 命中 %d 条\n",
			c.name, len(ix.post), terms, len(hits))
	}

	// 第 2 关：命中了，谁排第一？同一批候选，两套公式各排一次。
	ix := build(dict)
	terms := dict(q)
	cands := ix.matchAll(terms)
	avg := ix.avgdl()
	fmt.Printf("\n② 打分决定名次：同一批 %d 条候选，TF-IDF 与 BM25 各排一次\n", len(cands))

	type row struct {
		id    int
		tfidf float64
		bm25  float64
	}
	rows := make([]row, 0, len(cands))
	for _, id := range cands {
		rows = append(rows, row{id, ix.tfidf(id, terms), ix.bm25(id, terms)})
	}
	fmt.Printf("  N=%d 篇  df(手机)=%d  df(屏幕)=%d  avgdl=%.2f  k1=%.1f b=%.2f\n\n",
		len(docs), len(ix.post["手机"]), len(ix.post["屏幕"]), avg, k1, b)

	byTFIDF := append([]row(nil), rows...)
	sort.SliceStable(byTFIDF, func(i, j int) bool {
		if byTFIDF[i].tfidf != byTFIDF[j].tfidf {
			return byTFIDF[i].tfidf > byTFIDF[j].tfidf
		}
		return byTFIDF[i].id < byTFIDF[j].id
	})
	for i, r := range byTFIDF {
		fmt.Printf("  TF-IDF #%d  doc%d  词数 %-2d  分数 %.4f   %s\n", i+1, r.id, ix.lens[r.id], r.tfidf, docs[r.id])
	}

	byBM25 := append([]row(nil), rows...)
	sort.SliceStable(byBM25, func(i, j int) bool {
		if byBM25[i].bm25 != byBM25[j].bm25 {
			return byBM25[i].bm25 > byBM25[j].bm25
		}
		return byBM25[i].id < byBM25[j].id
	})
	fmt.Println()
	for i, r := range byBM25 {
		fmt.Printf("  BM25   #%d  doc%d  词数 %-2d  分数 %.4f   %s\n", i+1, r.id, ix.lens[r.id], r.bm25, docs[r.id])
	}

	// 第 3 关：写进去的东西，多久能被搜到？refresh 周期说了算。
	fmt.Println("\n③ refresh 决定可见性：第 7 条商品在 t=1.5s 写完，分别在 t=3s / t=31s 查询")
	const newDoc = "手机屏幕总成"
	for _, interval := range []float64{1, 30} {
		for _, now := range []float64{3, 31} {
			if visible(1.5, now, interval) {
				fmt.Printf("  refresh=%2.0fs  t=%2.0fs  「%s」可搜到\n", interval, now, newDoc)
			} else {
				fmt.Printf("  refresh=%2.0fs  t=%2.0fs  「%s」搜不到（数据在，只是还看不见）\n", interval, now, newDoc)
			}
		}
	}

	fmt.Println("\n三关各决定一件事，报出来的症状却是同一句「搜不到」：")
	fmt.Println("  分词 → 能找到几条（0 / 2 / 4，同一份数据、同一个查询）")
	fmt.Println("  打分 → 谁排第一（堆词的那家店从第 1 掉到第 4）")
	fmt.Println("  刷新 → 写完多久能搜到（1s 与 30s，差 30 秒的「搜不到」）")
}

// visible 是 refresh 的模型，不是 Elasticsearch 的实现：
// 每 interval 秒跑一次 refresh，只有最近一次 refresh 之前写完的文档才进可搜索的段。
// 真实实现在 45.3：那边有 1s 与 30s 两种配置下的写入耗时与段数实测。
func visible(writtenAt, now, interval float64) bool {
	last := math.Floor(now/interval) * interval
	return writtenAt <= last
}
