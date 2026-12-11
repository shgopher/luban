// 43.9 生产版辅助：Kafka「按批压缩、broker 不解压」的压缩率/吞吐实测
//
// 纯内存压缩，不含网络与磁盘，只看「压缩比、压缩吞吐、解压吞吐」三件事。
// 跑法：go run ./compress
package main

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"fmt"
	"io"
	"time"
)

// 10 万条订单 JSON（一条约 124 B），模拟真实的「批消息」
func makeBatch(n int) []byte {
	var b bytes.Buffer
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `{"orderId":"ORD%08d","userId":"U%06d","sku":"SKU-%04d","qty":%d,"amount":%d.%02d,"ts":1698888888,"region":"cn-hangzhou"}`, i, i%5000, i%200, i%3+1, i%1000, i%100)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func measure(level int, raw []byte) (size int, enc, dec time.Duration) {
	var buf bytes.Buffer
	start := time.Now()
	w, _ := gzip.NewWriterLevel(&buf, level)
	w.Write(raw)
	w.Close()
	enc = time.Since(start)

	start = time.Now()
	r, _ := gzip.NewReader(bytes.NewReader(buf.Bytes()))
	out, _ := io.ReadAll(r)
	dec = time.Since(start)
	if !bytes.Equal(out, raw) { // 无损：往返必须字节相同
		panic("round-trip mismatch")
	}
	return buf.Len(), enc, dec
}

func main() {
	raw := makeBatch(100_000)
	mb := float64(len(raw)) / (1 << 20)
	fmt.Printf("原始数据 %.1f MB（10 万条订单 JSON，平均 %d B/条）\n\n", mb, len(raw)/100_000)
	fmt.Printf("%-22s %-10s %-12s %-12s %s\n", "模式", "压缩后", "压缩率", "压缩吞吐", "解压吞吐")
	for _, c := range []struct {
		name  string
		level int
	}{
		{"gzip BestSpeed", flate.BestSpeed},
		{"gzip Default", flate.DefaultCompression},
		{"gzip BestCompression", flate.BestCompression},
	} {
		size, enc, dec := measure(c.level, raw)
		fmt.Printf("%-22s %-10s %-12.1f %-12s %s\n", c.name,
			fmt.Sprintf("%.1f MB", float64(size)/(1<<20)),
			float64(len(raw))/float64(size),
			fmt.Sprintf("%.0f MB/s", mb/enc.Seconds()),
			fmt.Sprintf("%.0f MB/s", mb/dec.Seconds()))
	}
}
