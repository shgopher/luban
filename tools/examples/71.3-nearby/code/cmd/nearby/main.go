// 原理版：不装 Redis，用 7 个位置槽把「附近的人」这条流水线跑一遍。
// 它回答三个问题：距离怎么算、候选怎么筛、同一档位里谁排前面。
package main

import (
	"fmt"
	"math"
	"sort"
)

const R = 6371000.0 // 地球半径，米（全书口径 R = 6371 km）

func rad(d float64) float64 { return d * math.Pi / 180 }

// Haversine 是生产用的球面距离公式。
func Haversine(lat1, lng1, lat2, lng2 float64) float64 {
	dp, dl := rad(lat2-lat1), rad(lng2-lng1)
	h := math.Sin(dp/2)*math.Sin(dp/2) +
		math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * R * math.Asin(math.Min(1, math.Sqrt(h)))
}

// Equirect 是等距圆柱近似：把纬度差、经度差各自换成米再求斜边。
// 只用来手算核对；2 km 内与 haversine 差不到 1 m。
func Equirect(lat1, lng1, lat2, lng2 float64) float64 {
	x := rad(lng2-lng1) * math.Cos(rad((lat1+lat2)/2))
	y := rad(lat2 - lat1)
	return R * math.Hypot(x, y)
}

type slot struct {
	uid    string
	lat    float64
	lng    float64
	online bool
	acc    int // GPS 精度，米
	active int // 活跃度，越大越活跃
	dist   float64
}

func main() {
	q := slot{lat: 39.996794, lng: 116.481050} // 查询者位置（北京）
	all := []*slot{
		{uid: "u1", lat: 39.996850, lng: 116.480950, online: true, acc: 8, active: 5},
		{uid: "u2", lat: 39.997200, lng: 116.482000, online: true, acc: 12, active: 9},
		{uid: "u3", lat: 39.999500, lng: 116.487000, online: true, acc: 20, active: 3},
		{uid: "u4", lat: 40.003000, lng: 116.470000, online: true, acc: 90, active: 7},
		{uid: "u5", lat: 39.996000, lng: 116.480000, online: false, acc: 10, active: 4},
		{uid: "u6", lat: 39.950000, lng: 116.500000, online: true, acc: 15, active: 8},
		{uid: "u7", lat: 39.998000, lng: 116.483000, online: true, acc: 350, active: 6},
	}

	var hit []*slot
	fmt.Printf("%-4s %10s %12s %6s  %s\n", "uid", "等距(m)", "haversine(m)", "档", "结果")
	for _, p := range all {
		p.dist = Haversine(q.lat, q.lng, p.lat, p.lng)
		fmt.Printf("%-4s %10.1f %12.2f %6d", p.uid, Equirect(q.lat, q.lng, p.lat, p.lng), p.dist, int(p.dist/100))
		switch {
		case !p.online:
			fmt.Println("  剔除：心跳过期")
		case p.acc > 100:
			fmt.Println("  剔除：精度太差")
		case p.dist > 2000:
			fmt.Println("  剔除：超出 2 km")
		default:
			fmt.Println("  入选")
			hit = append(hit, p)
		}
	}

	// 排序键：先按 100 m 档位，同档按活跃度降序，再按 uid 保证稳定
	sort.Slice(hit, func(i, j int) bool {
		bi, bj := int(hit[i].dist/100), int(hit[j].dist/100)
		if bi != bj {
			return bi < bj
		}
		if hit[i].active != hit[j].active {
			return hit[i].active > hit[j].active
		}
		return hit[i].uid < hit[j].uid
	})
	fmt.Println("\n排序结果：")
	for i, p := range hit {
		fmt.Printf("  第 %d 名 %s  %.2f m（档 %d，活跃 %d）\n", i+1, p.uid, p.dist, int(p.dist/100), p.active)
	}

	// 用「按精确距离排」当对照：档位排序把谁提到了前面
	byDist := append([]*slot(nil), hit...)
	sort.Slice(byDist, func(i, j int) bool { return byDist[i].dist < byDist[j].dist })
	fmt.Printf("\n扫描 %d 个候选，算了 %d 次距离（朴素召回是 O(n)）\n", len(all), len(all))
	fmt.Printf("真实最近：%s（%.2f m）；档位排序后的第 1 名：%s（%.2f m）\n",
		byDist[0].uid, byDist[0].dist, hit[0].uid, hit[0].dist)
}
