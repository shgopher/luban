// 原理版：不连任何数据库，40 行算清「向量检索」到底在算什么。
// 6 条文档、3 维向量、1 条查询；cosine 相似度排序取前 3。
// 3 维是手写的，只为让手算表能一行行对上——生产里是模型输出的 768 维，见 64.7。
package main

import (
	"fmt"
	"math"
	"sort"
)

type doc struct {
	text string
	vec  []float64
}

// 三个分量依次代表「数码属性 / 户外属性 / 价格敏感」三个人为定义的方向。
var docs = []doc{
	{"手机电池不耐用，想买个充电宝", []float64{0.9, 0.1, 0.3}},
	{"65W 快充充电器", []float64{0.8, 0.1, 0.4}},
	{"双人露营帐篷", []float64{0.1, 0.9, 0.3}},
	{"户外防晒衣", []float64{0.1, 0.8, 0.25}},
	{"咖啡豆 中度烘焙", []float64{0, 0.1, 0.9}},
	{"婴儿纸尿裤 大包装", []float64{0, 0.2, 0.7}},
}

// cosine 相似度：两个向量夹角的余弦，只看方向不看长度。
func cosine(a, b []float64) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func main() {
	q := doc{"出门手机没电了", []float64{0.85, 0.15, 0.2}}
	order := []int{0, 1, 2, 3, 4, 5}
	sort.Slice(order, func(i, j int) bool {
		return cosine(q.vec, docs[order[i]].vec) > cosine(q.vec, docs[order[j]].vec)
	})

	fmt.Println("查询：", q.text, q.vec)
	for _, k := range order {
		fmt.Printf("d%d  cos=%.4f  %s\n", k+1, cosine(q.vec, docs[k].vec), docs[k].text)
	}
	fmt.Printf("取前 3 条：d %d %d %d\n", order[0]+1, order[1]+1, order[2]+1)
}
