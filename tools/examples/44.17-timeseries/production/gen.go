// 生产版数据发生器：固定种子生成 3 天、15 秒粒度的时序点，输出 JSONEachRow。
// device 是高基数字段（200 个），故意不放进 ORDER BY / 物化视图的 GROUP BY。
package main

import (
	"bufio"
	"fmt"
	"math"
	"math/rand"
	"os"
	"time"
)

func main() {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	r := rand.New(rand.NewSource(4417))
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	metrics := []string{"cpu_usage", "http_requests"}
	regions := []string{"cn", "us"}
	for t := start; t.Before(end); t = t.Add(15 * time.Second) {
		for _, m := range metrics {
			for _, region := range regions {
				device := fmt.Sprintf("d-%03d", r.Intn(200))
				base := 50.0
				if m == "http_requests" {
					base = 120.0
				}
				v := base + 10*math.Sin(float64(t.Unix())/1800) + r.NormFloat64()*0.25
				fmt.Fprintf(w, "{\"ts\":\"%s\",\"metric\":\"%s\",\"region\":\"%s\",\"device\":\"%s\",\"value\":%.3f}\n",
					t.Format("2006-01-02 15:04:05"), m, region, device, v)
			}
		}
	}
}
