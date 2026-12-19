// 原理版：GeoHash 把二维压成一维，以及「9 格为什么不够」。
// 只依赖标准库：go run main.go（不装 Redis、不装任何索引库）。
package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

const earthR = 6371000.0                         // 地球半径（米），和书里的 R=6371 km 对齐
const deg = math.Pi / 180                        //
const b32 = "0123456789bcdefghjkmnpqrstuvwxyz"   // GeoHash 的 32 个字符表：没有 a/i/l/o

// haversine：球面上两点的大圆距离（米）。先算弧度差，再套公式。
func haversine(lat1, lng1, lat2, lng2 float64) float64 {
	dlat, dlng := (lat2-lat1)*deg, (lng2-lng1)*deg
	a := math.Sin(dlat/2)*math.Sin(dlat/2) +
		math.Cos(lat1*deg)*math.Cos(lat2*deg)*math.Sin(dlng/2)*math.Sin(dlng/2)
	if a > 1 {
		a = 1
	}
	return 2 * earthR * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// encode：经纬度交替二分（全局第 0 位给经度），每 5 位出一个字符，得到 p 个字符的前缀。
// 注意「全局第几位」不能每字符归零：5 位一字符是奇数，下一字符的起始轴会翻转。
func encode(lat, lng float64, p int) string {
	latLo, latHi, lngLo, lngHi := -90.0, 90.0, -180.0, 180.0
	var sb strings.Builder
	bit, ch, nbit := 0, 0, 0
	for sb.Len() < p {
		if nbit%2 == 0 { // 全局偶数位给经度
			mid := (lngLo + lngHi) / 2
			if lng >= mid {
				ch = ch<<1 | 1
				lngLo = mid
			} else {
				ch <<= 1
				lngHi = mid
			}
		} else { // 奇数位给纬度
			mid := (latLo + latHi) / 2
			if lat >= mid {
				ch = ch<<1 | 1
				latLo = mid
			} else {
				ch <<= 1
				latHi = mid
			}
		}
		if bit++; bit == 5 {
			sb.WriteByte(b32[ch])
			bit, ch = 0, 0
		}
		nbit++
	}
	return sb.String()
}

// cell 是「这个前缀对应的格子」：格号 (li,ai) 就是上面那些二分位拼成的小整数。
type cell struct{ lonBits, latBits uint }

func (c cell) of(lat, lng float64) (li, ai uint32) {
	nl, na := float64(uint64(1)<<c.lonBits), float64(uint64(1)<<c.latBits)
	li = uint32(math.Floor((lng + 180) / 360 * nl))
	ai = uint32(math.Floor((lat + 90) / 180 * na))
	if li >= uint32(nl) {
		li = uint32(nl) - 1
	}
	if ai >= uint32(na) {
		ai = uint32(na) - 1
	}
	return
}

// 格子边长（米）@纬度：经向随 cos(纬度) 收缩，纬向恒定。
func (c cell) size(lat float64) (cw, ch float64) {
	cw = 360 / float64(uint64(1)<<c.lonBits) * 111320 * math.Cos(lat*deg)
	ch = 180 / float64(uint64(1)<<c.latBits) * 111320
	return
}

func (c cell) key(li, ai uint32) uint64 { return uint64(ai)<<32 | uint64(li) }

// index 就是「格号 → 点编号」的倒排表。
type index struct {
	c       cell
	buckets map[uint64][]int32
	lat     []float64
	lng     []float64
}

func build(lat, lng []float64, p int) *index {
	bits := uint(5 * p)
	ix := &index{c: cell{lonBits: (bits + 1) / 2, latBits: bits / 2},
		buckets: make(map[uint64][]int32, len(lat)/8+16), lat: lat, lng: lng}
	for i := range lat {
		li, ai := ix.c.of(lat[i], lng[i])
		k := ix.c.key(li, ai)
		ix.buckets[k] = append(ix.buckets[k], int32(i))
	}
	return ix
}

// query 查 (2k+1)^2 格：k=1 是 3×3=9 格，k=2 是 5×5=25 格；经度越界按 ±180 回绕。
func (ix *index) query(lat, lng float64, k int) (ids []int32, cells int) {
	li0, ai0 := ix.c.of(lat, lng)
	nl, na := int(uint64(1)<<ix.c.lonBits), int(uint64(1)<<ix.c.latBits)
	for d := -k; d <= k; d++ {
		ai := int(ai0) + d
		if ai < 0 || ai >= na {
			continue
		}
		for e := -k; e <= k; e++ {
			li := ((int(li0)+e)%nl + nl) % nl // 回绕：跨 180° 不丢格
			cells++
			ids = append(ids, ix.buckets[ix.c.key(uint32(li), uint32(ai))]...)
		}
	}
	return
}

func main() {
	const n = 20000
	lat, lng := gen(n)
	ix := build(lat, lng, 6)
	cw, ch := ix.c.size(39.9042)
	fmt.Printf("原理版数据：n=%d（2 万点，20 个城市团）；p=6 的格子在北京 %.0f m × %.0f m\n", n, cw, ch)
	fmt.Printf("北京 (39.9042,116.4074) 前缀：p=5 %q，p=6 %q，p=7 %q\n",
		encode(39.9042, 116.4074, 5), encode(39.9042, 116.4074, 6), encode(39.9042, 116.4074, 7))

	const r = 1000.0
	qs := sample(lat, lng, r, 250, rand.New(rand.NewSource(20261218)))
	truth := brute(lat, lng, qs)
	fmt.Printf("r=1 km × 250 次查询：真值平均 %.1f 个结果\n\n", meanLen(truth))

	// 手算样例：查北京城中心。9 格看到多少、漏了多少，可以拿纸笔核对。
	q := query{39.9042, 116.4074, r}
	fmt.Printf("手算样例：查询点 (39.9042,116.4074)，r=1 km，真值 %d 个\n", len(brute(lat, lng, []query{q})[0]))
	for _, k := range []int{1, 2} {
		ids, cells := ix.query(q.lat, q.lng, k)
		fmt.Printf("  k=%d → %d 格，候选 %d 条，命中真值 %d 条\n", k, cells, len(ids), hit(ids, brute(lat, lng, []query{q})[0]))
	}

	fmt.Printf("\n%-26s %7s %7s %9s %9s %9s\n", "查法", "格数", "A", "召回", "候选/查询", "结果/查询")
	for _, tc := range []struct {
		name string
		k    int
	}{
		{"强制 9 格(k=1)", 1},
		{"强制 25 格(k=2)", 2},
		{"自适应 k=ceil(r/c_min)", adaptive(cw, ch, r)},
	} {
		row(tc.name, ix, qs, truth, tc.k)
	}
}

func adaptive(cw, ch, r float64) int {
	if k := int(math.Ceil(r / math.Min(cw, ch))); k > 1 {
		return k
	}
	return 1
}

// row 跑一档查法：A = 候选/结果，召回 = 命中/结果。这两个数与机器快慢无关。
func row(name string, ix *index, qs []query, truth [][]int32, k int) {
	var totCand, totRes, hitN, totCells int
	for i, q := range qs {
		ids, cells := ix.query(q.lat, q.lng, k)
		set := make(map[int32]struct{}, len(truth[i]))
		for _, id := range truth[i] {
			set[id] = struct{}{}
		}
		for _, id := range ids {
			if _, ok := set[id]; ok {
				hitN++
			}
		}
		totCand += len(ids)
		totRes += len(truth[i])
		totCells += cells
	}
	a := float64(totCand) / float64(totRes)
	recall := float64(hitN) / float64(totRes)
	qn := float64(len(qs))
	fmt.Printf("%-26s %7.1f %7.2f %8.2f%% %9.1f %9.1f\n",
		name, float64(totCells)/qn, a, recall*100, float64(totCand)/qn, float64(totRes)/qn)
}

type query struct {
	lat, lng, r float64
}

func hit(ids []int32, truth []int32) int {
	set := make(map[int32]struct{}, len(truth))
	for _, id := range truth {
		set[id] = struct{}{}
	}
	n := 0
	for _, id := range ids {
		if _, ok := set[id]; ok {
			n++
		}
	}
	return n
}

func sample(lat, lng []float64, r float64, n int, rng *rand.Rand) []query {
	qs := make([]query, n)
	for i := range qs {
		j := rng.Intn(len(lat))
		qs[i] = query{lat[j], lng[j], r}
	}
	return qs
}

// brute 暴力全扫求真值：每次查询 O(n)，故意用最笨的办法。
func brute(lat, lng []float64, qs []query) [][]int32 {
	out := make([][]int32, len(qs))
	for i, q := range qs {
		for j := range lat {
			if haversine(q.lat, q.lng, lat[j], lng[j]) <= q.r {
				out[i] = append(out[i], int32(j))
			}
		}
	}
	return out
}

func meanLen(xs [][]int32) float64 {
	t := 0
	for _, x := range xs {
		t += len(x)
	}
	return float64(t) / float64(len(xs))
}

// gen 造点：20 个城市各一团（±0.03° 方框内均匀），加全国均匀噪声。
func gen(n int) (lat, lng []float64) {
	cities := [][2]float64{{39.9042, 116.4074}, {31.2304, 121.4737}, {23.1291, 113.2644},
		{22.5431, 114.0579}, {30.5728, 104.0668}, {30.2741, 120.1551}, {30.5928, 114.3055},
		{34.3416, 108.9398}, {32.0603, 118.7969}, {29.5630, 106.5516}, {39.0842, 117.2009},
		{31.2989, 120.5853}, {28.2282, 112.9388}, {34.7466, 113.6254}, {36.0671, 120.3826},
		{41.8057, 123.4315}, {38.9140, 121.6147}, {24.4798, 118.0894}, {24.8801, 102.8329},
		{45.8038, 126.5350}}
	rng := rand.New(rand.NewSource(42))
	noise := n / 20
	per := (n - noise) / len(cities)
	for _, c := range cities {
		for j := 0; j < per; j++ {
			lat = append(lat, c[0]+(rng.Float64()-0.5)*0.06)
			lng = append(lng, c[1]+(rng.Float64()-0.5)*0.06)
		}
	}
	for len(lat) < n {
		lat = append(lat, 18+rng.Float64()*36)
		lng = append(lng, 73+rng.Float64()*62)
	}
	return
}

