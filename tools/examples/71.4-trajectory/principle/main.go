// 71.4 轨迹压缩的最小实现：一条轨迹 → delta + zigzag + varint 字节流，再解回来对账。
// 独立模块，go run . 就能跑：不装 MySQL、不依赖生产版代码。
package main

import (
	"fmt"
	"strings"
)

type Pt struct{ TS, Lng, Lat int64 } // Lng/Lat 是放大成整数的定点坐标（单位 1e-7 度）

// varint：7 位一组存，最高位当「后面还有字节」的开关。0–127 只占 1 字节。
func putVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// zigzag：把有符号差值折到无符号空间，-1 只占 1 字节（否则负数补码要写满 10 字节）。
func zigzag(v int64) uint64 { return uint64(v<<1) ^ uint64(v>>63) }

func hex(b []byte) string {
	parts := make([]string, len(b))
	for i := range b {
		parts[i] = fmt.Sprintf("%02x", b[i])
	}
	return strings.Join(parts, " ")
}

func main() {
	pts := []Pt{
		{1793510400, 206724500, 398632100},
		{1793510403, 206724556, 398632118},
		{1793510410, 206724612, 398632131},
		{1793510411, 206724631, 398632145},
		{1793510419, 206724700, 398632160},
	}
	var buf []byte
	var pTS, pLng, pLat int64
	fmt.Printf("%-2s %-11s %-5s %-7s %-7s %-8s %-8s %-26s %s\n",
		"i", "ts", "d_ts", "d_lng", "d_lat", "zz_lng", "zz_lat", "本点字节", "n")
	for i, p := range pts {
		var row []byte
		if i == 0 { // 第一个点没有前一个点可比，坐标和时间直接写绝对值
			row = putVarint(row, uint64(p.TS))
			row = putVarint(row, zigzag(p.Lng))
			row = putVarint(row, zigzag(p.Lat))
			fmt.Printf("%-2d %-11d %-5s %-7s %-7s %-8s %-8s %-26s %d\n",
				i, p.TS, "-", "-", "-", "-", "-", hex(row), len(row))
		} else {
			dTS, dLng, dLat := p.TS-pTS, p.Lng-pLng, p.Lat-pLat
			row = putVarint(row, uint64(dTS))
			row = putVarint(row, zigzag(dLng))
			row = putVarint(row, zigzag(dLat))
			fmt.Printf("%-2d %-11d %-5d %-7d %-7d %-8d %-8d %-26s %d\n",
				i, p.TS, dTS, dLng, dLat, zigzag(dLng), zigzag(dLat), hex(row), len(row))
		}
		buf = append(buf, row...)
		pTS, pLng, pLat = p.TS, p.Lng, p.Lat
	}
	fmt.Printf("total=%d B / %d 点 = %.2f B/点\n", len(buf), len(pts), float64(len(buf))/float64(len(pts)))
	fmt.Printf("hex: %s\n", hex(buf))
	fmt.Printf("首个点 %d B，后 4 个点共 %d B（平均 %.2f B/点）\n",
		15, len(buf)-15, float64(len(buf)-15)/4)
}