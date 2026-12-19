// 第 71 章概论的「四笔账」：一条位置记录走完本章要算的四个数。
//
// 只依赖标准库，输入写死，输出逐行稳定——同一份代码在任何机器、任何 Go 1.21+ 上
// 都应打印出完全相同的四行。每个输入都标了它来自哪一节的实测，改动输入就等于改账，
// 必须回去同步那一节的正文。
package main

import (
	"fmt"
	"math"
)

// ---------------------------------------------------------------- 账 1 的输入
//
// 8 个城市的 WGS84 坐标：71.1 实测 A 表格里逐行列出的那一批（另 2 城的偏移落在同样的区间内）。
var cities = []struct {
	name     string
	lat, lng float64
}{
	{"北京", 39.996794, 116.481050},
	{"上海", 31.230400, 121.473700},
	{"广州", 23.129100, 113.264400},
	{"西安", 34.341600, 108.939800},
	{"乌鲁木齐", 43.825600, 87.616800},
	{"拉萨", 29.652000, 91.172100},
	{"三亚", 18.252800, 109.511900},
	{"哈尔滨", 45.803800, 126.535000},
}

const (
	ax = 6378245.0             // GCJ-02 公开近似式用的长半轴
	ee = 0.0066934216229659432 // 同上的第一偏心率平方
)

type point struct{ lng, lat float64 }

func outOfChina(p point) bool {
	return p.lng < 72.004 || p.lng > 137.8347 || p.lat < 0.8293 || p.lat > 55.8271
}

func transformLat(x, y float64) float64 {
	ret := -100.0 + 2.0*x + 3.0*y + 0.2*y*y + 0.1*x*y + 0.2*math.Sqrt(math.Abs(x))
	ret += (20.0*math.Sin(6.0*x*math.Pi) + 20.0*math.Sin(2.0*x*math.Pi)) * 2.0 / 3.0
	ret += (20.0*math.Sin(y*math.Pi) + 40.0*math.Sin(y/3.0*math.Pi)) * 2.0 / 3.0
	ret += (160.0*math.Sin(y/12.0*math.Pi) + 320*math.Sin(y*math.Pi/30.0)) * 2.0 / 3.0
	return ret
}

func transformLng(x, y float64) float64 {
	ret := 300.0 + x + 2.0*y + 0.1*x*x + 0.1*x*y + 0.1*math.Sqrt(math.Abs(x))
	ret += (20.0*math.Sin(6.0*x*math.Pi) + 20.0*math.Sin(2.0*x*math.Pi)) * 2.0 / 3.0
	ret += (20.0*math.Sin(x*math.Pi) + 40.0*math.Sin(x/3.0*math.Pi)) * 2.0 / 3.0
	ret += (150.0*math.Sin(x/12.0*math.Pi) + 300.0*math.Sin(x/30.0*math.Pi)) * 2.0 / 3.0
	return ret
}

// wgs84ToGCJ02 正向加偏：手机 GPS 给的坐标 → 国内高德/腾讯底图用的坐标。
func wgs84ToGCJ02(p point) point {
	if outOfChina(p) {
		return p
	}
	dLat := transformLat(p.lng-105.0, p.lat-35.0)
	dLng := transformLng(p.lng-105.0, p.lat-35.0)
	radLat := p.lat / 180.0 * math.Pi
	magic := 1 - ee*math.Sin(radLat)*math.Sin(radLat)
	sqrtMagic := math.Sqrt(magic)
	dLat = (dLat * 180.0) / ((ax * (1 - ee)) / (magic * sqrtMagic) * math.Pi)
	dLng = (dLng * 180.0) / (ax / sqrtMagic * math.Cos(radLat) * math.Pi)
	return point{lng: p.lng + dLng, lat: p.lat + dLat}
}

// metersPerDeg 把「度」换算成「米」：经度方向越靠北越短，纬度方向基本不变。
func metersPerDeg(lat float64) (east, north float64) {
	rad := lat * math.Pi / 180.0
	m := 6335439.0 / math.Pow(1-ee*math.Sin(rad)*math.Sin(rad), 1.5) // 子午圈曲率半径
	n := 6378137.0 / math.Sqrt(1-ee*math.Sin(rad)*math.Sin(rad))     // 卯酉圈曲率半径
	return n * math.Pi / 180.0 * math.Cos(rad), m * math.Pi / 180.0
}

// haversine 球面距离（米），R = 6371 km，全书统一口径。
func haversine(a, b point) float64 {
	const R = 6371000.0
	rad := math.Pi / 180.0
	dLat := (b.lat - a.lat) * rad
	dLng := (b.lng - a.lng) * rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(a.lat*rad)*math.Cos(b.lat*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * R * math.Asin(math.Sqrt(h))
}

func main() {
	account1() // 坐标系：加偏到底偏多少米
	account2() // 空间索引：要查几圈格子、白算多少
	account3() // 距离：错误公式能错到几倍、显示该给到哪一档
	account4() // 轨迹：一个点几字节、一年几 TB、假里程怎么来的
}

// 账 1：同一个点在两套坐标系里的差。
func account1() {
	minOff, maxOff := math.Inf(1), 0.0
	var bjEast, bjNorth, bjDist, bjAz float64
	for _, c := range cities {
		w := point{lng: c.lng, lat: c.lat}
		g := wgs84ToGCJ02(w)
		eastPerDeg, northPerDeg := metersPerDeg(c.lat)
		east := (g.lng - w.lng) * eastPerDeg
		north := (g.lat - w.lat) * northPerDeg
		dist := haversine(w, g) // 合成用球面距离：东西/北向分量是椭球口径，直接勾股会多算 0.2%
		az := math.Atan2(east, north) * 180.0 / math.Pi
		if az < 0 {
			az += 360
		}
		if dist < minOff {
			minOff = dist
		}
		if dist > maxOff {
			maxOff = dist
		}
		if c.name == "北京" {
			bjEast, bjNorth, bjDist, bjAz = east, north, dist, az
		}
	}
	// 用一个标定出来的「平均偏移向量」去纠偏，剩下的残差有多大：
	// 极差的一半就是单靠一个向量纠偏时必须容忍的误差上界。
	rangeM := maxOff - minOff
	fmt.Printf("[1] 坐标系：北京 东 %+.2f / 北 %+.2f = 合成 %.2f m（方位 %.1f°）；8 城 %.2f–%.2f m、极差 %.2f m，用一次平均向量纠偏仍有 ±%.2f m 残差\n",
		bjEast, bjNorth, bjDist, bjAz, minOff, maxOff, rangeM, rangeM/2)
}

// 账 2：一次「附近 1 km」要查几圈格子、每个结果背后白算了多少候选。
func account2() {
	// 输入：71.2 原理版实测——p=6 在北京的格子是 938 m × 611 m；
	// k=1（9 格）候选 110.7 / 结果 68.7，k=2（25 格）候选 257.8 / 结果 68.7。
	const r = 1000.0                     // 圈选半径，米
	const cellShort = 611.0              // p=6 格子短边，米（决定 k 的下界）
	const cellLong = 938.0               // p=6 格子长边，米
	const k9Cand, k25Cand = 110.7, 257.8 // 候选/查询（2 万点、250 次查询的均值）
	const k25Hit = 68.7                  // 结果（真值）/查询
	const recall9 = 92.65                // 9 格的召回率（%），71.2 实测

	k := int(math.Ceil(r / cellShort))
	cells := (2*k + 1) * (2*k + 1)
	a9 := k9Cand / k25Hit
	a25 := k25Cand / k25Hit
	fmt.Printf("[2] 索引：r=%.0f m、p=6 格 %.0f×%.0f m → c_min=%.0f → k=ceil(r/c_min)=%d → %d 格；9 格 A=%.2f 召回 %.2f%%，25 格 A=%.2f 召回 100%%；候选多 %.2f 倍换 %.2f 个百分点召回\n",
		r, cellLong, cellShort, cellShort, k, cells, a9, recall9, a25, k25Cand/k9Cand, 100-recall9)
}

// 账 3：把「经纬度差直接当米」用，1 公里能错成 1.3 公里。
func account3() {
	// 输入：40°N 每度经度的真实米数（71.3 实测 85,393 m）与朴素常数 111.32 km/度。
	const trueEastPerDeg = 85393.0
	const naivePerDeg = 111320.0
	d := 1000.0
	naive := d * naivePerDeg / trueEastPerDeg
	// 显示分档口径（与 71.3 一致）：100 m 内；100 m–1 km 按 100 m；1–10 km 按 1 km。
	bucket := func(dist float64) string {
		switch {
		case dist < 100:
			return "「100 米内」"
		case dist < 1000:
			lo := math.Floor(dist/100) * 100
			return fmt.Sprintf("「%.0f–%.0f 米」", lo, lo+100)
		default:
			lo := math.Floor(dist / 1000)
			return fmt.Sprintf("「%.0f–%.0f 公里」", lo, lo+1)
		}
	}
	fmt.Printf("[3] 距离：40°N 正东 %.0f m，纯经纬度差算成 %.1f m（+%.1f m，+%.2f%%）；显示必须分档：真实 297 m → %s，真实 988 m → %s\n",
		d, naive, naive-d, (naive-d)/d*100, bucket(297), bucket(988))
}

// 账 4：一个点占几字节、一年几 TB、静止一小时为什么会跑出三十公里。
func account4() {
	// 输入：71.4 实测——delta+zigzag varint 4.38 B/点；分段表 + 空间倒排 34.2 B/点；
	// 静止 σ=5 m、1 Hz、步长均值 8.69 m。
	const bytesPerPoint = 4.38
	const storedBytesPerPoint = 34.2
	const pointsPerDay = 1e8
	const stepMeters = 8.69
	const steps = 3600.0

	blobMB := bytesPerPoint * 1e6 / 1e6                  // 100 万点压成多少 MB
	gbPerDay := storedBytesPerPoint * pointsPerDay / 1e9 // 十进制 GB
	hot90 := gbPerDay * 90
	replicas := hot90 * 3
	yearArchive := gbPerDay * 365
	km := stepMeters * steps / 1000
	fmt.Printf("[4] 轨迹：%.2f B/点（100 万点 %.2f MB）；按 %.1f B/点存 1 亿点/天 → %.2f GB/天 → 90 天 %.1f GB → ×3 副本 %.2f TB → 1 年 %.2f TB；静止 σ=5 m 一小时 %.2f km\n",
		bytesPerPoint, blobMB, storedBytesPerPoint, gbPerDay, hot90, replicas/1000, yearArchive/1000, km)
}
