// 71.8 地图瓦片与渲染：生产版源站（纯标准库）
// 提供 /tiles/{z}/{x}/{y}.png（栅格瓦片）与 .json（简化矢量瓦片），带 ETag / Cache-Control / 审图号头。
package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
)

var (
	originHits atomic.Int64
	generated  atomic.Int64
	approvalNo = "GS(2026)1234号"
)

func tilePNG(z, x, y int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	bg := color.RGBA{246, 243, 236, 255}
	line := color.RGBA{214, 208, 194, 255}
	road := color.RGBA{255, 196, 87, 255}
	for py := 0; py < 256; py++ {
		for px := 0; px < 256; px++ {
			c := bg
			if px%32 == 0 || py%32 == 0 {
				c = line
			}
			// 用瓦片编号决定一条模拟道路的走向，保证同一瓦片每次生成一致
			if (z+x+y)%2 == 0 && py == 96+((x*17+y*31)%40) {
				c = road
			}
			if (z+x+y)%2 == 1 && px == 96+((x*13+y*7)%40) {
				c = road
			}
			img.SetRGBA(px, py, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func validTile(z, x, y int) bool {
	if z < 0 || z > 22 {
		return false
	}
	n := 1 << z
	return x >= 0 && x < n && y >= 0 && y < n
}

func tileJSON(z, x, y int) []byte {
	n := float64(int(1) << z)
	lon := func(tx int) float64 { return float64(tx)/n*360 - 180 }
	lat := func(ty int) float64 {
		return 180 / math.Pi * math.Atan(math.Sinh(math.Pi*(1-2*float64(ty)/n)))
	}
	obj := map[string]any{
		"z": z, "x": x, "y": y, "extent": 4096,
		"bbox": []float64{lon(x), lat(y + 1), lon(x + 1), lat(y)},
		"layers": []map[string]any{
			{"name": "roads", "features": []map[string]any{
				{"id": 1, "type": "LineString", "coords": [][]int{{0, 2048}, {4096, 2048}}},
				{"id": 2, "type": "LineString", "coords": [][]int{{2048, 0}, {2048, 4096}}},
			}},
		},
		"approval_no": approvalNo,
	}
	b, _ := json.Marshal(obj)
	return b
}

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	http.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int64{
			"origin_hits": originHits.Load(), "tiles_generated": generated.Load(),
		})
	})
	http.HandleFunc("/tiles/", func(w http.ResponseWriter, r *http.Request) {
		// /tiles/{z}/{x}/{y}.png 或 .json
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/tiles/"), "/")
		if len(parts) != 3 {
			http.NotFound(w, r)
			return
		}
		z, e1 := strconv.Atoi(parts[0])
		x, e2 := strconv.Atoi(parts[1])
		name := parts[2]
		dot := strings.LastIndex(name, ".")
		if e1 != nil || e2 != nil || dot < 0 {
			http.NotFound(w, r)
			return
		}
		y, e3 := strconv.Atoi(name[:dot])
		ext := name[dot+1:]
		if e3 != nil || !validTile(z, x, y) || (ext != "png" && ext != "json") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid tile", "detail": "z须0-22且x,y在0..2^z-1内"})
			return
		}
		originHits.Add(1)
		var body []byte
		ct := "image/png"
		if ext == "png" {
			body = tilePNG(z, x, y)
			generated.Add(1)
		} else {
			body = tileJSON(z, x, y)
			ct = "application/vnd.mapbox-vector-tile+json"
		}
		sum := sha1.Sum(body)
		etag := `"` + hex.EncodeToString(sum[:8]) + `"`
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Header().Set("ETag", etag)
		w.Header().Set("X-Tile-Format", ext)
		w.Header().Set("X-Map-Approval-No", approvalNo) // 地图展示必须带审图号
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Write(body)
	})
	fmt.Println("tile origin listening on", addr)
	http.ListenAndServe(addr, nil)
}
