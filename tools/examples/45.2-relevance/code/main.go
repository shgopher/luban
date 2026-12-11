package main

// 45.2 原理层：同一批文档上，TF-IDF 与 BM25 怎么打分、排名为什么不同。
// 不依赖任何服务，`go run .` 即可。
//
// 语料与切分来自 code/corpus.json —— 那里的 title_terms / body_terms 是
// 本机 Elasticsearch 8.15.3 + analysis-smartcn 对同一段文本的真实切分结果，
// 所以这一层算出来的 BM25 分，能和 es/main.go 里 ES 自己给的 _score 逐位对账。

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
)

type doc struct {
	ID          int      `json:"id"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	TitleTerms  []string `json:"title_terms"`
	BodyTerms   []string `json:"body_terms"`
	Sales       int      `json:"sales"`
	PublishDate string   `json:"publish_date"`
	Relevance   int      `json:"relevance"` // 人工标注：0 不相关 … 3 最相关，只用于 NDCG
}

const (
	k1 = 1.2
	b  = 0.75
)

var query = []string{"手机", "屏幕"}

// idf：Lucene 的 BM25 写法，和 ES _explain 里的完全一致
func idf(N, n float64) float64 { return math.Log(1 + (N-n+0.5)/(n+0.5)) }

// tfNorm：BM25 的词频项。tf 涨到一定程度就不再涨（饱和），
// dl 比 avgdl 长时分母变大（长度惩罚）。
func tfNorm(freq, dl, avgdl, k1, b float64) float64 {
	return freq / (freq + k1*(1-b+b*dl/avgdl))
}

func main() {
	raw, err := os.ReadFile("corpus.json")
	if err != nil {
		panic(err)
	}
	var docs []doc
	if err := json.Unmarshal(raw, &docs); err != nil {
		panic(err)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].ID < docs[j].ID })

	// ---------- 0. 语料与切分 ----------
	fmt.Println("== 0. 语料（title 字段的切分来自真实 smartcn）==")
	for _, d := range docs {
		fmt.Printf("doc%-2d [%d] %v\n", d.ID, len(d.TitleTerms), d.TitleTerms)
	}

	// ---------- 1. 统计量 ----------
	N := float64(len(docs))
	dl := make([]float64, len(docs))
	tf := make([]map[string]float64, len(docs))
	df := map[string]float64{}
	avgdl := 0.0
	for i, d := range docs {
		dl[i] = float64(len(d.TitleTerms))
		avgdl += dl[i]
		tf[i] = map[string]float64{}
		seen := map[string]bool{}
		for _, t := range d.TitleTerms {
			tf[i][t]++
			if !seen[t] {
				seen[t] = true
				df[t]++
			}
		}
	}
	avgdl /= N

	// ---------- 2. 查询词的 tf / df / idf ----------
	fmt.Println("\n== 1. 查询词「手机 屏幕」的统计量 ==")
	fmt.Printf("文档总数 N = %.0f，title 平均长度 avgdl = %.2f\n", N, avgdl)
	for _, t := range query {
		fmt.Printf("term %-4s df = %.0f  idf = %.6f\n", t, df[t], idf(N, df[t]))
	}

	// ---------- 3. BM25 逐项拆解 doc2（对应 ES _explain）----------
	fmt.Println("\n== 2. BM25 逐项拆解 doc2（与 ES _explain 对账）==")
	idx := indexOf(docs, 2)
	total := 0.0
	for _, t := range query {
		f := tf[idx][t]
		if f == 0 {
			continue
		}
		id := idf(N, df[t])
		tn := tfNorm(f, dl[idx], avgdl, k1, b)
		part := (k1 + 1) * id * tn
		total += part
		fmt.Printf("term %-4s freq=%.0f idf=%.6f tf=%.7f boost=%.1f → %.8f\n",
			t, f, id, tn, k1+1, part)
	}
	fmt.Printf("doc2 BM25 合计 = %.8f\n", total)

	// ---------- 4. TF-IDF vs BM25 排名 ----------
	tfidf := make([]float64, len(docs))
	bm25 := make([]float64, len(docs))
	for i := range docs {
		for _, t := range query {
			f := tf[i][t]
			if f == 0 {
				continue
			}
			tfidf[i] += f * math.Log(N/df[t]) // 经典 TF-IDF：线性、不做长度归一
			bm25[i] += (k1 + 1) * idf(N, df[t]) * tfNorm(f, dl[i], avgdl, k1, b)
		}
	}

	fmt.Println("\n== 3. 每个文档的两套得分 ==")
	fmt.Printf("%-5s %-6s %-9s %-9s %-4s %s\n", "doc", "词数", "TF-IDF", "BM25", "标注", "标题")
	for i, d := range docs {
		fmt.Printf("doc%-2d %-6.0f %-9.4f %-9.4f %-4d %s\n",
			d.ID, dl[i], tfidf[i], bm25[i], d.Relevance, d.Title)
	}

	tfRank := rankBy(docs, tfidf)
	bmRank := rankBy(docs, bm25)
	fmt.Printf("\nTF-IDF 排名：%s\n", fmtRank(docs, tfRank, tfidf))
	fmt.Printf("BM25   排名：%s\n", fmtRank(docs, bmRank, bm25))

	// ---------- 5. 离线评估：NDCG@5 ----------
	fmt.Println("\n== 4. 离线评估 NDCG@5（标注见 corpus.json 的 relevance）==")
	fmt.Printf("TF-IDF  NDCG@5 = %.4f\n", ndcgAt(docs, tfRank, 5))
	fmt.Printf("BM25    NDCG@5 = %.4f\n", ndcgAt(docs, bmRank, 5))

	// ---------- 6. k1：饱和 ----------
	fmt.Println("\n== 5. k1 控制“出现多少次就不再加分”（dl=avgdl）==")
	fmt.Println("tf     k1=0.6    k1=1.2    k1=2.0")
	for _, f := range []float64{1, 2, 3, 5, 10, 20, 50} {
		fmt.Printf("%-6.0f %-9.4f %-9.4f %-9.4f\n", f,
			tfNorm(f, 1, 1, 0.6, b), tfNorm(f, 1, 1, 1.2, b), tfNorm(f, 1, 1, 2.0, b))
	}

	// ---------- 7. b：长度惩罚 ----------
	long := indexOf(docs, 1) // doc1 是关键词堆砌的长标题
	fmt.Printf("\n== 6. b 控制“长文档扣多少”（doc1，标题 %d 个 term）==\n", int(dl[long]))
	fmt.Println("b      doc1 BM25")
	for _, bb := range []float64{0, 0.3, 0.75, 1.0} {
		s := 0.0
		for _, t := range query {
			f := tf[long][t]
			if f == 0 {
				continue
			}
			s += (k1 + 1) * idf(N, df[t]) * tfNorm(f, dl[long], avgdl, k1, bb)
		}
		fmt.Printf("%-6.2f %.4f\n", bb, s)
	}

	// ---------- 8. 字段权重：title^3 ----------
	fmt.Println("\n== 7. 字段权重 title^3（只是把 title 的分乘 3，不改排序逻辑）==")
	boosted := make([]float64, len(docs))
	copy(boosted, bm25)
	for i := range boosted {
		boosted[i] *= 3
	}
	fmt.Printf("title^3 排名：%s\n", fmtRank(docs, rankBy(docs, boosted), boosted))
	fmt.Println("注意：单一字段上乘常数不改变名次——boost 要跨字段才有用（见生产版 multi_match）。")

	// ---------- 9. 业务权重淹没相关性 ----------
	fmt.Println("\n== 8. 业务权重（销量）把相关性淹没 ==")
	biz := make([]float64, len(docs))
	for i := range docs {
		biz[i] = bm25[i] * math.Log1p(float64(docs[i].Sales))
	}
	bizRank := rankBy(docs, biz)
	fmt.Printf("BM25×log1p(销量) 排名：%s\n", fmtRank(docs, bizRank, biz))
	fmt.Printf("NDCG@5 = %.4f（纯 BM25 是 %.4f）\n", ndcgAt(docs, bizRank, 5), ndcgAt(docs, bmRank, 5))
}

func indexOf(docs []doc, id int) int {
	for i, d := range docs {
		if d.ID == id {
			return i
		}
	}
	panic("no such doc")
}

func rankBy(docs []doc, scores []float64) []int {
	idx := make([]int, len(docs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, c int) bool { return scores[idx[a]] > scores[idx[c]] })
	return idx
}

func fmtRank(docs []doc, order []int, scores []float64) string {
	s := ""
	for _, i := range order {
		s += fmt.Sprintf("doc%d(%.3f) ", docs[i].ID, scores[i])
	}
	return s
}

// ndcgAt：DCG = Σ rel_i / log2(i+1)，NDCG = DCG / IDCG
func ndcgAt(docs []doc, order []int, k int) float64 {
	if k > len(order) {
		k = len(order)
	}
	dcg := 0.0
	for i := 0; i < k; i++ {
		dcg += float64(docs[order[i]].Relevance) / math.Log2(float64(i+2))
	}
	rels := make([]int, len(docs))
	for i, d := range docs {
		rels[i] = d.Relevance
	}
	sort.Sort(sort.Reverse(sort.IntSlice(rels)))
	idcg := 0.0
	for i := 0; i < k; i++ {
		idcg += float64(rels[i]) / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}
