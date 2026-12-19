// 71.6 POI 与地址库建设：原理版（纯标准库）
// 跑法：go run .
// 多源 POI 进来后：标准化名字 → 两两打分 → 过阈值合并成主 POI，过不了进人工复核。
package main

import (
	"fmt"
	"math"
	"strings"
)

type RawPOI struct {
	ID, Source, Name, Phone string
	Lat, Lng                float64
}

type Canonical struct {
	ID      string
	Name    string
	Norm    string
	Sources []string
}

func normalize(name string) string {
	// 全角括号转半角、删掉括号里的分店名、去空格与连字符
	r := strings.NewReplacer("（", "(", "）", ")", "－", "-", " ", "", "　", "")
	s := r.Replace(strings.ToLower(strings.TrimSpace(name)))
	for {
		i := strings.Index(s, "(")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], ")")
		if j < 0 {
			s = s[:i]
			break
		}
		s = s[:i] + s[i+j+1:]
	}
	return s
}

func bigrams(s string) map[string]bool {
	out := map[string]bool{}
	r := []rune(s)
	for i := 0; i+1 < len(r); i++ {
		out[string(r[i:i+2])] = true
	}
	return out
}

func nameSim(a, b string) float64 {
	if a == b {
		return 1
	}
	A, B := bigrams(a), bigrams(b)
	if len(A) == 0 || len(B) == 0 {
		return 0
	}
	inter := 0
	for g := range A {
		if B[g] {
			inter++
		}
	}
	return 2 * float64(inter) / float64(len(A)+len(B))
}

func distM(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * R * math.Asin(math.Sqrt(a))
}

// 评分：名字相似占 0.45，距离占 0.35（50 米线性衰减到 0），电话相同占 0.20。
func score(a, b RawPOI) (total, ns, ds float64, phone bool) {
	ns = nameSim(normalize(a.Name), normalize(b.Name))
	d := distM(a.Lat, a.Lng, b.Lat, b.Lng)
	ds = math.Max(0, 1-d/50)
	total = 0.45*ns + 0.35*ds
	if a.Phone != "" && a.Phone == b.Phone {
		phone = true
		total += 0.20
	}
	return
}

func main() {
	raws := []RawPOI{
		{"r1", "A", "老张牛肉面(万达店)", "13800000001", 39.996800, 116.481050},
		{"r2", "B", "老张牛肉面（万达广场店）", "13800000001", 39.996820, 116.481080},
		{"r3", "A", "蜜雪冰城(万达店)", "", 39.997500, 116.482000},
		{"r4", "B", "蜜雪冰城(万达店)", "", 39.997990, 116.482010},
		{"r5", "A", "库迪咖啡(万达店)", "", 39.996900, 116.481200},
		{"r6", "C", "瑞幸咖啡(万达店)", "", 39.996905, 116.481205},
		{"r7", "A", "星巴克(万达店)", "13900000002", 39.996500, 116.480800},
		{"r8", "C", "星巴克(万达广场店)", "13900000002", 39.996510, 116.480810},
	}

	fmt.Println("== 1) 名字标准化 ==")
	for _, r := range raws {
		fmt.Printf("%s %-24s → %s\n", r.ID, r.Name, normalize(r.Name))
	}

	fmt.Println("\n== 2) 候选两两打分（只打同规格/附近候选，这里为了看清全部列出）==")
	const mergeTh, reviewTh = 0.80, 0.55
	parent := map[string]string{}
	var find func(string) string
	find = func(x string) string {
		if parent[x] == "" {
			parent[x] = x
		}
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	for i := 0; i < len(raws); i++ {
		for j := i + 1; j < len(raws); j++ {
			t, ns, ds, ph := score(raws[i], raws[j])
			if t < reviewTh {
				continue
			}
			d := distM(raws[i].Lat, raws[i].Lng, raws[j].Lat, raws[j].Lng)
			verdict := "复核"
			if t >= mergeTh {
				verdict = "合并"
				a, b := find(raws[i].ID), find(raws[j].ID)
				if a != b {
					parent[b] = a
				}
			}
			fmt.Printf("%s × %s：名似=%.2f 距=%.1fm(%.2f) 电话同=%v → 总分=%.3f → %s\n",
				raws[i].ID, raws[j].ID, ns, d, ds, ph, t, verdict)
		}
	}

	fmt.Println("\n== 3) 归并结果 ==")
	groups := map[string][]RawPOI{}
	order := []string{}
	for _, r := range raws {
		root := find(r.ID)
		if _, ok := groups[root]; !ok {
			order = append(order, root)
		}
		groups[root] = append(groups[root], r)
	}
	canon := 0
	for _, root := range order {
		canon++
		g := groups[root]
		srcs := []string{}
		for _, r := range g {
			srcs = append(srcs, r.Source+":"+r.ID)
		}
		fmt.Printf("POI-%02d %-10s 共 %d 个来源：%s\n", canon, normalize(g[0].Name), len(g), strings.Join(srcs, ", "))
	}
	fmt.Printf("原始 %d 条 → 主 POI %d 个（合并掉 %d 条）\n", len(raws), canon, len(raws)-canon)
}
