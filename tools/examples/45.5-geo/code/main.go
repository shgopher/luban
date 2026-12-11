// 45.5 地理空间检索：原理版。
//
// 只用标准库，`go run .` 直接跑。回答四个问题：
//   1. 一个经纬度怎么变成 geohash 前缀，位数和格子尺寸是什么关系；
//   2. 前缀查「附近」为什么必须查 9 格，格子多大才能保证不漏；
//   3. 只查 1 格到底漏多少（拿暴力算距离当真值，量召回率）；
//   4. 为什么取回来必须重算距离排序（编码序 ≠ 距离序）。
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
)

// base32 的字母表：0-9 之后跳过 a、i、l、o。跳这三个字母是为了避免和 0/1 手抄混淆。
const base32 = "0123456789bcdefghjkmnpqrstuvwxyz"

// 地球平均半径（米）。Redis 自己用的是 6372797.560856，见正文对账那一节。
const earthR = 6371008.8

// cell 是一个 geohash 格子：经度范围（含左不含右）和纬度范围。
type cell struct {
	lonMin, lonMax, latMin, latMax float64
}

func (c cell) width() float64  { return c.lonMax - c.lonMin }  // 经度方向的度宽
func (c cell) height() float64 { return c.latMax - c.latMin }  // 纬度方向的度高

// encode 把一个经纬度编成 bits 位的整数，同时返回它所在的格子。
// 逐位交错：第 0 位是经度、第 1 位是纬度，之后交替。每一位都是「把当前区间二分，取上半还是下半」。
func encode(lng, lat float64, bits int) (uint64, cell) {
	c := cell{-180, 180, -90, 90}
	var val uint64
	for i := 0; i < bits; i++ {
		if i%2 == 0 { // 偶数位取经度
			mid := (c.lonMin + c.lonMax) / 2
			val <<= 1
			if lng >= mid {
				val |= 1
				c.lonMin = mid
			} else {
				c.lonMax = mid
			}
		} else { // 奇数位取纬度
			mid := (c.latMin + c.latMax) / 2
			val <<= 1
			if lat >= mid {
				val |= 1
				c.latMin = mid
			} else {
				c.latMax = mid
			}
		}
	}
	return val, c
}

// b32 把整数编码成字符串：从最高位起每 5 位一个字符。
// 52 位只能整出 10 个字符（50 位），剩下 2 位在 Redis 的 GEOHASH 里补 3 个 0 凑成第 11 个字符。
func b32(val uint64, bits int) string {
	var sb strings.Builder
	for s := bits - 5; s >= 0; s -= 5 {
		sb.WriteByte(base32[(val>>uint(s))&31])
	}
	return sb.String()
}

// cellOf 只做「这个经纬度落在哪个格子」，用来拿格子边界。
func cellOf(lng, lat float64, bits int) cell {
	_, c := encode(lng, lat, bits)
	return c
}

// neighbors 返回 3×3 共 9 个格子的前缀：先还原格子边界，再取每个邻格的中心点重新编码。
//
// 为什么不用位运算拼：位运算快但难读，而且越界（跨 180° 经线、贴近极点）要单独处理。
// 走「邻格中心 → 重新编码」这条路，越界只是坐标回绕，逻辑和算法一致，出错能看出来。
func neighbors(lng, lat float64, bits int) []string {
	c := cellOf(lng, lat, bits)
	w, h := c.width(), c.height()
	seen := map[string]bool{}
	var out []string
	for dj := -1; dj <= 1; dj++ {
		for di := -1; di <= 1; di++ {
			// 取邻格中心：中心点离边界半个格子，浮点误差不会把它推到别的格子去。
			clng := c.lonMin + (float64(di)+0.5)*w
			clat := c.latMin + (float64(dj)+0.5)*h
			// 经度绕回 [-180,180)，纬度夹到极点附近。
			for clng < -180 {
				clng += 360
			}
			for clng >= 180 {
				clng -= 360
			}
			clat = math.Max(-89.999999, math.Min(89.999999, clat))
			p := b32(mustEncode(clng, clat, bits), bits)
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func mustEncode(lng, lat float64, bits int) uint64 {
	v, _ := encode(lng, lat, bits)
	return v
}

// haversine 算球面上两点的距离（米）：把经纬度当球面角，套余弦定理的稳定版本。
func haversine(lng1, lat1, lng2, lat2 float64) float64 {
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthR * math.Asin(math.Sqrt(a))
}

// mfmt 小于 10 米时保留两位小数，否则取整——52 位的 0.46 米否则会被打成 0。
func mfmt(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.2f", v)
	}
	return fmt.Sprintf("%.0f", v)
}

type poi struct {
	id       string
	lng, lat float64
}

func main() {
	fmt.Println("== 1. 位数与格子尺寸（北京纬度 39.99 附近，单位：米）==")
	fmt.Printf("%4s %8s %14s %14s\n", "位数", "base32字", "格子经度宽", "格子纬度宽")
	for _, bits := range []int{20, 25, 30, 35, 40, 52} {
		c := cellOf(116.48, 39.99, bits)
		// 把「度」换成「米」：经度方向要乘 cos(纬度)，纬度方向不用。
		wm := c.width() * 111320 * math.Cos(39.99*math.Pi/180)
		hm := c.height() * 111320
		fmt.Printf("%4d %8s %14s %14s\n", bits, strconv.Itoa(bits/5), mfmt(wm), mfmt(hm))
	}

	fmt.Println("\n== 2. 一个点怎么编出来（前 12 位逐位手算）==")
	lng, lat := 116.481050, 39.996794
	fmt.Printf("输入 经度 %.6f 纬度 %.6f\n", lng, lat)
	c := cell{-180, 180, -90, 90}
	for i := 0; i < 12; i++ {
		if i%2 == 0 {
			mid := (c.lonMin + c.lonMax) / 2
			bit := 0
			if lng >= mid {
				bit = 1
				c.lonMin = mid
			} else {
				c.lonMax = mid
			}
			fmt.Printf("位%2d 经度 分界 %.6f → 取%d → 区间 [%.6f, %.6f]\n", i, mid, bit, c.lonMin, c.lonMax)
		} else {
			mid := (c.latMin + c.latMax) / 2
			bit := 0
			if lat >= mid {
				bit = 1
				c.latMin = mid
			} else {
				c.latMax = mid
			}
			fmt.Printf("位%2d 纬度 分界 %.6f → 取%d → 区间 [%.6f, %.6f]\n", i, mid, bit, c.latMin, c.latMax)
		}
	}

	v52, cell52 := encode(lng, lat, 52)
	fmt.Printf("\n52 位整数 = %d\n", v52)
	fmt.Printf("前 10 位 base32 = %s  ← Redis 返回的是它再加一个 '0'\n", b32(v52, 52))
	fmt.Printf("格子范围 经度 [%.6f, %.6f] 纬度 [%.6f, %.6f]\n",
		cell52.lonMin, cell52.lonMax, cell52.latMin, cell52.latMax)

	v2, _ := encode(116.514203, 39.905409, 52)
	fmt.Printf("第二个点 前 10 位 = %s\n", b32(v2, 52))

	fmt.Println("\n== 3. 相邻 9 格：贴边 2 米的两个点 ==")
	const bits = 30
	ca := cellOf(116.488027, 39.99, bits)
	fmt.Printf("30 位格子经度范围 [%.6f, %.6f]，宽 %.6f 度\n", ca.lonMin, ca.lonMax, ca.width())
	for _, p := range []struct {
		name     string
		lng, lat float64
	}{{"A", 116.488027, 39.99}, {"B", 116.488047, 39.99}} {
		vv, _ := encode(p.lng, p.lat, bits)
		fmt.Printf("%s %.6f 前缀 %s   距 A %.2f 米\n", p.name, p.lng, b32(vv, bits),
			haversine(p.lng, p.lat, 116.488027, 39.99))
	}
	nb := neighbors(116.488027, 39.99, bits)
	fmt.Printf("A 的 9 格：%s\n", strings.Join(nb, " "))

	fmt.Println("\n== 4. 9 格到底能覆盖多大半径（采样 2 万次，看落在 9 格之外的比例）==")
	fmt.Printf("%12s %12s %12s\n", "r/格子短边", "9 格漏点率", "25 格漏点率")
	wm := ca.width() * 111320 * math.Cos(39.99*math.Pi/180)
	hm := ca.height() * 111320
	shortSide := math.Min(wm, hm)
	rng := rand.New(rand.NewSource(455))
	for _, ratio := range []float64{0.5, 0.8, 1.0, 1.2, 1.5, 2.0} {
		r := ratio * shortSide
		miss, miss25 := 0, 0
		const n = 20000
		for i := 0; i < n; i++ {
			// 查询点均匀落在中心格里
			plng := ca.lonMin + rng.Float64()*ca.width()
			plat := ca.latMin + rng.Float64()*ca.height()
			// 半径内的一个随机方向、随机距离
			ang := rng.Float64() * 2 * math.Pi
			d := r * math.Sqrt(rng.Float64())
			qlng := plng + d*math.Cos(ang)/(111320*math.Cos(plat*math.Pi/180))
			qlat := plat + d*math.Sin(ang)/111320
			qv, _ := encode(qlng, qlat, bits)
			qp := b32(qv, bits)
			found, found25 := false, false
			for _, x := range nb2(plng, plat, bits, 1) {
				if x == qp {
					found = true
					break
				}
			}
			for _, x := range nb2(plng, plat, bits, 2) {
				if x == qp {
					found25 = true
					break
				}
			}
			if !found {
				miss++
			}
			if !found25 {
				miss25++
			}
		}
		fmt.Printf("%12.1f %11.1f%% %11.1f%%\n", ratio,
			100*float64(miss)/n, 100*float64(miss25)/n)
	}

	fmt.Println("\n== 5. 召回率：只查 1 格 vs 查 9 格 vs 暴力真值 ==")
	pois := makePOIs(1000)
	for _, b := range []int{25, 30} {
		stat := map[string]int{"1 格": 0, "9 格": 0, "total": 0}
		var example string
		r := 3000.0
		for k := 0; k < 200; k++ {
			q := pois[rng.Intn(len(pois))]
			truth := 0
			for _, p := range pois {
				if haversine(q.lng, q.lat, p.lng, p.lat) <= r {
					truth++
				}
			}
			stat["total"] += truth
			qp := b32(mustEncode(q.lng, q.lat, b), b)
			hit9 := map[string]bool{}
			for _, x := range nb2(q.lng, q.lat, b, 1) {
				hit9[x] = true
			}
			for _, p := range pois {
				if haversine(q.lng, q.lat, p.lng, p.lat) > r {
					continue
				}
				pp := b32(mustEncode(p.lng, p.lat, b), b)
				if pp == qp {
					stat["1 格"]++
				}
				if hit9[pp] {
					stat["9 格"]++
				} else if example == "" {
					example = fmt.Sprintf("漏掉的点 %s：距查询点 %.0f 米，前缀 %s ≠ %s",
						p.id, haversine(q.lng, q.lat, p.lng, p.lat), pp, qp)
				}
			}
		}
		c := cellOf(116.48, 39.99, b)
		fmt.Printf("%d 位（格子 %.2f km × %.2f km），半径 3 km，真值共 %d 个候选：\n",
			b, c.width()*111320*math.Cos(39.99*math.Pi/180)/1000, c.height()*111320/1000, stat["total"])
		fmt.Printf("  只查 1 格召回 %.1f%%   查 9 格召回 %.1f%%\n",
			100*float64(stat["1 格"])/float64(stat["total"]), 100*float64(stat["9 格"])/float64(stat["total"]))
		if example != "" {
			fmt.Printf("  %s\n", example)
		}
	}

	fmt.Println("\n== 6. 编码序不等于距离序（取回后必须重算）==")
	q := poi{"q", 116.48, 39.99}
	near := []poi{}
	for _, p := range pois {
		if haversine(q.lng, q.lat, p.lng, p.lat) <= 2000 {
			near = append(near, p)
		}
	}
	sort.Slice(near, func(i, j int) bool { // 按 geohash 整数升序，模拟 zset 的 score 序
		return mustEncode(near[i].lng, near[i].lat, 52) < mustEncode(near[j].lng, near[j].lat, 52)
	})
	if len(near) > 5 {
		near = near[:5]
	}
	fmt.Println("按 score 取前 5 个（编码序）：")
	for _, p := range near {
		fmt.Printf("  %s 距 %.0f 米\n", p.id, haversine(q.lng, q.lat, p.lng, p.lat))
	}
	sort.Slice(near, func(i, j int) bool {
		return haversine(q.lng, q.lat, near[i].lng, near[i].lat) < haversine(q.lng, q.lat, near[j].lng, near[j].lat)
	})
	fmt.Println("同一批重算距离后（距离序）：")
	for _, p := range near {
		fmt.Printf("  %s 距 %.0f 米\n", p.id, haversine(q.lng, q.lat, p.lng, p.lat))
	}
}

// nb2 返回半径 ring 圈的格子前缀（ring=1 → 9 格，ring=2 → 25 格）。
func nb2(lng, lat float64, bits, ring int) []string {
	c := cellOf(lng, lat, bits)
	w, h := c.width(), c.height()
	seen := map[string]bool{}
	var out []string
	for dj := -ring; dj <= ring; dj++ {
		for di := -ring; di <= ring; di++ {
			clng := c.lonMin + (float64(di)+0.5)*w
			clat := c.latMin + (float64(dj)+0.5)*h
			for clng < -180 {
				clng += 360
			}
			for clng >= 180 {
				clng -= 360
			}
			clat = math.Max(-89.999999, math.Min(89.999999, clat))
			p := b32(mustEncode(clng, clat, bits), bits)
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// makePOIs 在「北京五环」这个大约 30km × 25km 的范围里撒点，模拟附近的人/车。
func makePOIs(n int) []poi {
	rng := rand.New(rand.NewSource(20251211))
	out := make([]poi, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, poi{
			id:  fmt.Sprintf("p%03d", i),
			lng: 116.30 + rng.Float64()*0.35,
			lat: 39.86 + rng.Float64()*0.24,
		})
	}
	return out
}
