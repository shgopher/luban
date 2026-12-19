// 71.8 地图瓦片与渲染：原理版
// 从经纬度算瓦片索引（z/x/y），打印金字塔表、离线包瓦片数、矢量瓦片坐标换算与边界校验。
package main

import (
	"fmt"
	"math"
)

const earthRadius = 6378137.0

func lonLatToTile(lon, lat float64, z int) (int, int) {
	n := float64(int(1) << z)
	x := int(math.Floor((lon + 180) / 360 * n))
	lat = math.Max(math.Min(lat, 85.05112878), -85.05112878)
	latRad := lat * math.Pi / 180
	y := int(math.Floor((1 - math.Log(math.Tan(latRad)+1/math.Cos(latRad))/math.Pi) / 2 * n))
	return clamp(x, 0, int(n)-1), clamp(y, 0, int(n)-1)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tileLon(x, z int) float64 {
	n := float64(int(1) << z)
	return float64(x)/n*360 - 180
}

func tileLat(y, z int) float64 {
	n := float64(int(1) << z)
	return math.Atan(math.Sinh(math.Pi*(1-2*float64(y)/n))) * 180 / math.Pi
}

func resolution(z int, lat float64) float64 {
	return 2 * math.Pi * earthRadius * math.Cos(lat*math.Pi/180) / float64(int(1)<<z) / 256
}

func quadkey(x, y, z int) string {
	s := make([]byte, z)
	for i := z; i > 0; i-- {
		digit := byte('0')
		if x&(1<<(i-1)) != 0 {
			digit |= 1
		}
		if y&(1<<(i-1)) != 0 {
			digit |= 2
		}
		s[z-i] = digit
	}
	return string(s)
}

func countTiles(z int, lonMin, latMin, lonMax, latMax float64) (int, int, int, int, int) {
	x0, y0 := lonLatToTile(lonMin, latMax, z) // 左上
	x1, y1 := lonLatToTile(lonMax, latMin, z) // 右下
	nx, ny := x1-x0+1, y1-y0+1
	return x0, y0, x1, y1, nx * ny
}

func main() {
	beijingLon, beijingLat := 116.4811, 39.9968

	fmt.Println("=== 1) 瓦片金字塔：天安门附近 (116.4811, 39.9968) ===")
	fmt.Printf("%-4s %-6s %-6s %-16s %-16s %-12s %-10s\n", "z", "x", "y", "tile_lon_范围", "tile_lat_范围", "地面分辨率", "quadkey")
	for z := 10; z <= 15; z++ {
		x, y := lonLatToTile(beijingLon, beijingLat, z)
		fmt.Printf("%-4d %-6d %-6d [%.5f,%.5f] [%.5f,%.5f] %-12.2f %-10s\n",
			z, x, y, tileLon(x, z), tileLon(x+1, z), tileLat(y+1, z), tileLat(y, z), resolution(z, beijingLat), quadkey(x, y, z))
	}

	fmt.Println("\n=== 2) 瓦片 bbox 反查中心：落回原经纬度（验证公式一致） ===")
	z := 12
	x, y := lonLatToTile(beijingLon, beijingLat, z)
	cLon := tileLon(x+1, z) - (tileLon(x+1, z)-tileLon(x, z))/2
	n := float64(int(1) << z)
	cLat := math.Atan(math.Sinh(math.Pi*(1-2*(float64(y)+0.5)/n))) * 180 / math.Pi
	// 用四角平均值更直观
	cLat2 := (tileLat(y, z) + tileLat(y+1, z)) / 2
	fmt.Printf("z=%d x=%d y=%d 经度中心≈%.5f 纬度中心（四角线性平均）≈%.5f 纬度中心（墨卡托）≈%.5f，原值 (%.4f, %.4f) 落在 bbox 内\n",
		z, x, y, cLon, cLat2, cLat, beijingLon, beijingLat)

	fmt.Println("\n=== 3) 离线地图包估算：北京城区 bbox (116.10,39.75)-(116.75,40.15) ===")
	lonMin, latMin, lonMax, latMax := 116.10, 39.75, 116.75, 40.15
	fmt.Printf("%-4s %-10s %-6s %-6s %-6s %-6s %-12s %-12s\n", "z", "x范围", "y范围", "nx", "ny", "瓦片数", "栅格约MB", "矢量约MB")
	total := 0
	for z := 12; z <= 16; z++ {
		x0, y0, x1, y1, cnt := countTiles(z, lonMin, latMin, lonMax, latMax)
		total += cnt
		fmt.Printf("%-4d %d-%d %d-%d %-6d %-6d %-6d %-12.2f %-12.2f\n",
			z, x0, x1, y0, y1, x1-x0+1, y1-y0+1, cnt, float64(cnt)*14/1024, float64(cnt)*9/1024)
	}
	fmt.Printf("合计 z12-z16 瓦片数=%d；按栅格14KB/片≈%.1fMB，矢量9KB/片≈%.1fMB（离线包按 zi 分卷全量下发）\n",
		total, float64(total)*14/1024, float64(total)*9/1024)

	fmt.Println("\n=== 4) 矢量瓦片：extent=4096 坐标精度与简化阈值 ===")
	for _, vz := range []int{12, 14, 16} {
		units := 360.0 / float64(int(1)<<vz) / 4096
		mPerUnitLon := units * 111320 * math.Cos(beijingLat*math.Pi/180)
		tol := 0.5 * resolution(vz, beijingLat)
		fmt.Printf("z=%d 每单位经度=%.6f°（≈%.2fm），0.5px 简化容差≈%.2fm；z=%d 的瓦片在 z+1 中拆成 4 片\n",
			vz, units, mPerUnitLon, tol, vz)
	}

	fmt.Println("\n=== 5) 边界与异常输入 ===")
	cases := []struct {
		name     string
		lon, lat float64
		z        int
	}{
		{"正常北京", 116.4811, 39.9968, 12},
		{"北极越界(90°)被钳到85.0511", 0, 90, 3},
		{"南极越界(-90°)被钳到-85.0511", 0, -90, 3},
		{"国际日期变更线东侧(179.9)", 179.9, 0, 4},
		{"国际日期变更线西侧(-179.9)", -179.9, 0, 4},
	}
	for _, c := range cases {
		tx, ty := lonLatToTile(c.lon, c.lat, c.z)
		fmt.Printf("%-30s → z=%d x=%d y=%d（合法范围 0..%d）\n", c.name, c.z, tx, ty, (1<<c.z)-1)
	}
	fmt.Printf("z=12 时 x=4096 越界：%v；z=-1：%v；z=23：%v（超限直接拒绝，防止溢出与无效瓦片）\n",
		validTile(12, 4096, 0), validTile(-1, 0, 0), validTile(23, 0, 0))

	fmt.Println("\n=== 6) 缓存分层示意（一次缩放的瓦片请求量） ===")
	x0, y0 := lonLatToTile(116.40, 40.05, 12)
	x1, y1 := lonLatToTile(116.55, 39.95, 12)
	vis := (x1 - x0 + 1) * (y1 - y0 + 1)
	// 手机一屏约 4x7 片 z12，滑动时相邻预取 3 屏
	fmt.Printf("z12 视口约 %dx%d=%d 片；预取 3 屏≈%d 片；再看 z13 放大 4 倍≈%d 片\n",
		x1-x0+1, y1-y0+1, vis, vis*3, vis*4*3)
	fmt.Println("结论：瓦片 URL 必须稳定可缓存（/tiles/{z}/{x}/{y}.png），按 z/x/y 分层做浏览器缓存、CDN 缓存、磁盘缓存三级命中。")
}

func validTile(z, x, y int) bool {
	if z < 0 || z > 22 {
		return false
	}
	n := 1 << z
	return x >= 0 && x < n && y >= 0 && y < n
}
