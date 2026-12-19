// cmd/handcalc/main.go：把「WGS84 → GCJ-02 加偏」拆成 6 步，每步打印中间量，
// 供读者拿计算器和正文的手算表逐行对账。只用标准库，复制出去单独也能跑。
package main

import (
	"fmt"
	"math"
)

const ax, ee = 6378245.0, 0.00669342162296594323 // 克拉索夫斯基椭球：长半轴(米)、第一偏心率平方

type pt struct{ lng, lat float64 }

// polyLat / polyLng：两个公开近似式的多项式，输出单位是「米」。
func polyLat(x, y float64) float64 {
	return -100 + 2*x + 3*y + 0.2*y*y + 0.1*x*y + 0.2*math.Sqrt(math.Abs(x)) +
		(20*math.Sin(6*x*math.Pi)+20*math.Sin(2*x*math.Pi))*2/3 +
		(20*math.Sin(y*math.Pi)+40*math.Sin(y/3*math.Pi))*2/3 +
		(160*math.Sin(y/12*math.Pi)+320*math.Sin(y*math.Pi/30))*2/3
}

func polyLng(x, y float64) float64 {
	return 300 + x + 2*y + 0.1*x*x + 0.1*x*y + 0.1*math.Sqrt(math.Abs(x)) +
		(20*math.Sin(6*x*math.Pi)+20*math.Sin(2*x*math.Pi))*2/3 +
		(20*math.Sin(x*math.Pi)+40*math.Sin(x/3*math.Pi))*2/3 +
		(150*math.Sin(x/12*math.Pi)+300*math.Sin(x/30*math.Pi))*2/3
}

func haversine(a, b pt) float64 { // 球面距离，米；R=6371 km
	const R = 6371000.0
	rad := math.Pi / 180
	dLat, dLng := (b.lat-a.lat)*rad, (b.lng-a.lng)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(a.lat*rad)*math.Cos(b.lat*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * R * math.Asin(math.Sqrt(h))
}

func main() {
	w := pt{116.481050, 39.996794} // 北京，WGS84
	x, y := w.lng-105, w.lat-35    // 多项式以 (105°E, 35°N) 为原点
	dLat0, dLng0 := polyLat(x, y), polyLng(x, y)
	radLat := w.lat / 180 * math.Pi
	magic := 1 - ee*math.Sin(radLat)*math.Sin(radLat) // 椭球曲率项
	dLat := dLat0 * 180 / ((ax * (1 - ee)) / (magic * math.Sqrt(magic)) * math.Pi)
	dLng := dLng0 * 180 / (ax / math.Sqrt(magic) * math.Cos(radLat) * math.Pi)
	g := pt{w.lng + dLng, w.lat + dLat}

	fmt.Printf("相对原点 x=%.9f y=%.9f\n", x, y)
	fmt.Printf("多项式(米) dLat0=%.9f dLng0=%.9f\n", dLat0, dLng0)
	fmt.Printf("曲率 magic=%.12f sqrtMagic=%.12f\n", magic, math.Sqrt(magic))
	fmt.Printf("度增量 dLat=%+.9f dLng=%+.9f\n", dLat, dLng)
	fmt.Printf("GCJ-02 lng=%.9f lat=%.9f\n", g.lng, g.lat)
	fmt.Printf("合成偏移 %.5f m\n", haversine(w, g))
	fmt.Printf("定点1e-7 入=%d,%d 出=%d,%d\n", int(math.Round(w.lat*1e7)), int(math.Round(w.lng*1e7)),
		int(math.Round(g.lat*1e7)), int(math.Round(g.lng*1e7)))
}
