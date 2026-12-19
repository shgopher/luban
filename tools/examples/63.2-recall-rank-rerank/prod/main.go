// 63.2 生产版：从 Qdrant 取三路召回，在 Go 里做 RRF(k=60) 融合与 MMR 重排。
// 只依赖 Go 标准库（net/http + encoding/json），Qdrant 侧用 REST API。
// 运行：QDRANT_URL=http://127.0.0.1:6333 COLLECTION=items_current go run .
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
)

var (
	baseURL    = envOr("QDRANT_URL", "http://127.0.0.1:6333")
	collection = envOr("COLLECTION", "items_current")
	httpClient = &http.Client{}
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type point struct {
	ID      any            `json:"id"`
	Score   float64        `json:"score"`
	Payload map[string]any `json:"payload"`
}

func (p point) itemID() string {
	if s, ok := p.Payload["item_id"].(string); ok {
		return s
	}
	return fmt.Sprint(p.ID)
}

func (p point) category() string {
	if s, ok := p.Payload["category"].(string); ok {
		return s
	}
	return ""
}

func doJSON(method, path string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, baseURL+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d %s: %s", resp.StatusCode, path, string(raw))
	}
	return json.Unmarshal(raw, out)
}

// 一路向量召回：按指定命名向量的相似度取 top-K。
func searchVector(name string, limit int) ([]point, error) {
	var out struct {
		Result []point `json:"result"`
	}
	body := map[string]any{
		"vector":       map[string]any{"name": name, "vector": []float64{1, 0}},
		"limit":        limit,
		"with_payload": true,
	}
	err := doJSON("POST", "/collections/"+collection+"/points/search", body, &out)
	return out.Result, err
}

// 热门召回：按 payload 里的 hot_score 倒序取 top-K（要求该字段有 range 索引）。
func scrollHot(limit int) ([]point, error) {
	var out struct {
		Result struct {
			Points []point `json:"points"`
		} `json:"result"`
	}
	body := map[string]any{
		"limit":        limit,
		"order_by":     map[string]any{"key": "hot_score", "direction": "desc"},
		"with_payload": true,
	}
	err := doJSON("POST", "/collections/"+collection+"/points/scroll", body, &out)
	return out.Result.Points, err
}

// Qdrant 内置的 RRF 融合（只支持把向量 prefetch 放进同一次 query）。
func builtinRRF(limit int) ([]point, error) {
	var out struct {
		Result struct {
			Points []point `json:"points"`
		} `json:"result"`
	}
	body := map[string]any{
		"prefetch": []any{
			map[string]any{"query": []float64{1, 0}, "using": "collab", "limit": 5},
			map[string]any{"query": []float64{1, 0}, "using": "semantic", "limit": 5},
		},
		"query":        map[string]any{"fusion": "rrf"},
		"limit":        limit,
		"with_payload": true,
	}
	err := doJSON("POST", "/collections/"+collection+"/points/query", body, &out)
	return out.Result.Points, err
}

func rrf(k float64, lists ...[]string) map[string]float64 {
	s := map[string]float64{}
	for _, list := range lists {
		for i, id := range list {
			s[id] += 1 / (k + float64(i+1))
		}
	}
	return s
}

func topN(scores map[string]float64, n int) []string {
	type kv struct {
		id string
		s  float64
	}
	list := make([]kv, 0, len(scores))
	for id, s := range scores {
		list = append(list, kv{id, s})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].s == list[j].s {
			return list[i].id < list[j].id
		}
		return list[i].s > list[j].s
	})
	out := make([]string, 0, n)
	for i := 0; i < n && i < len(list); i++ {
		out = append(out, list[i].id)
	}
	return out
}

func mmr(cands []string, rel map[string]float64, category map[string]string, lambda float64, n int) (string, []string) {
	selected := make([]string, 0, n)
	used := map[string]bool{}
	steps := []string{}
	for len(selected) < n && len(selected) < len(cands) {
		best, bestScore := "", -1e9
		for _, c := range cands {
			if used[c] {
				continue
			}
			maxSim := 0.0
			for _, s := range selected {
				if category[c] == category[s] {
					maxSim = 1.0
				}
			}
			sc := lambda*rel[c] - (1-lambda)*maxSim
			if sc > bestScore {
				best, bestScore = c, sc
			}
		}
		selected = append(selected, best)
		steps = append(steps, fmt.Sprintf("%s(%.6f)", best, bestScore))
		used[best] = true
	}
	return steps[0], selected
}

func cats(list []string, category map[string]string) string {
	s := ""
	for _, id := range list {
		s += category[id] + " "
	}
	return s
}

func recallNames(points []point) []string {
	ids := make([]string, 0, len(points))
	for _, p := range points {
		ids = append(ids, p.itemID())
	}
	return ids
}

func main() {
	brief := len(os.Args) > 1 && os.Args[1] == "-brief"

	var info struct {
		Title   string `json:"title"`
		Version string `json:"version"`
	}
	if err := doJSON("GET", "/", nil, &info); err != nil {
		fmt.Printf("ERROR: qdrant 不可达: %v\n", err)
		os.Exit(1)
	}

	collab, err := searchVector("collab", 5)
	if err != nil {
		fmt.Printf("ERROR: 协同召回失败: %v\n", err)
		os.Exit(1)
	}
	semantic, err := searchVector("semantic", 5)
	if err != nil {
		fmt.Printf("ERROR: 向量召回失败: %v\n", err)
		os.Exit(1)
	}
	hot, err := scrollHot(5)
	if err != nil {
		fmt.Printf("ERROR: 热门召回失败: %v\n", err)
		os.Exit(1)
	}

	category := map[string]string{}
	for _, group := range [][]point{collab, semantic, hot} {
		for _, p := range group {
			category[p.itemID()] = p.category()
		}
	}

	collabIDs := recallNames(collab)
	semanticIDs := recallNames(semantic)
	hotIDs := recallNames(hot)

	rel := rrf(60, collabIDs, semanticIDs, hotIDs)
	byScore := topN(rel, 10)

	if brief {
		fmt.Printf("collection=%s hot=%v top10=%v\n", collection, hotIDs, byScore)
		return
	}

	fmt.Printf("Qdrant %s，collection（别名）= %s\n", info.Version, collection)
	fmt.Println("\n=== 三路召回（来自 Qdrant） ===")
	fmt.Printf("%-6s %v\n", "协同", collabIDs)
	fmt.Printf("%-6s %v\n", "向量", semanticIDs)
	fmt.Printf("%-6s %v\n", "热门", hotIDs)

	fmt.Println("\n=== Go 侧 RRF(k=60) 融合后 top10 ===")
	for _, id := range byScore {
		fmt.Printf("%-4s %.6f\n", id, rel[id])
	}
	fmt.Printf("类目：%s\n", cats(byScore, category))

	for _, lambda := range []float64{1.0, 0.7, 0.5} {
		_, out := mmr(byScore, rel, category, lambda, 10)
		uniq := map[string]bool{}
		for _, id := range out {
			uniq[category[id]] = true
		}
		top3 := map[string]bool{}
		for i := 0; i < 3 && i < len(out); i++ {
			top3[category[out[i]]] = true
		}
		sameAdj := 0
		for i := 1; i < len(out); i++ {
			if category[out[i]] == category[out[i-1]] {
				sameAdj++
			}
		}
		fmt.Printf("\nλ=%.1f：%v\n  类目：%s\n  前3位类目数 %d，相邻同类对 %d，全列表类目数 %d\n",
			lambda, out, cats(out, category), len(top3), sameAdj, len(uniq))
	}

	fmt.Println("\n=== Qdrant 内置 fusion=rrf（仅两路向量） ===")
	fused, err := builtinRRF(10)
	if err != nil {
		fmt.Printf("ERROR: 内置 RRF 查询失败: %v\n", err)
		os.Exit(1)
	}
	for _, p := range fused {
		fmt.Printf("%-4s %.4f  %s\n", p.itemID(), p.Score, p.category())
	}
}
