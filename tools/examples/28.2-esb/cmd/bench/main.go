package main

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"time"
)

// rawOrder 是旧系统送来的 XML 报文：id 与 amount 都是字符串字段。
type rawOrder struct {
	ID     string `xml:"id"`
	Amount string `xml:"amount"`
}

// wireOrder 是新系统要的结构：两个整数。
type wireOrder struct {
	ID     int64 `xml:"id"`
	Amount int64 `xml:"amount"`
}

const n = 20000

func main() {
	// 先准备同一批输入，两条路径用完全相同的 2 万条报文。
	msgs := make([]string, n)
	prepared := make([]rawOrder, n)
	for i := range msgs {
		msgs[i] = fmt.Sprintf("<order><id>%d</id><amount>%d</amount></order>", 1000+i, 100+i)
		if err := xml.Unmarshal([]byte(msgs[i]), &prepared[i]); err != nil {
			panic(err)
		}
	}

	// 跑 5 轮取中位数：单轮 2 万条太短，直接映射那条路径会被调度噪声放大。
	rounds := 5
	ratios := make([]float64, 0, rounds)
	var direct, viaXML int64
	for round := 1; round <= rounds; round++ {
		// 路径 A：内部已经是结构体，只做字段映射（元 → 分）。
		t0 := time.Now()
		direct = 0
		for _, r := range prepared {
			id, _ := strconv.ParseInt(r.ID, 10, 64)
			amt, _ := strconv.ParseFloat(r.Amount, 64)
			direct += id + int64(amt*100)
		}
		dDirect := time.Since(t0)

		// 路径 B：每过一次总线都要「序列化 → XML → 解析 → 映射」，数字与路径 A 对拍。
		t0 = time.Now()
		viaXML = 0
		for _, r := range prepared {
			id, _ := strconv.ParseInt(r.ID, 10, 64)
			amt, _ := strconv.ParseFloat(r.Amount, 64)
			w := wireOrder{ID: id, Amount: int64(amt * 100)}
			out, err := xml.Marshal(w) // 转成 XML 给下一个系统
			if err != nil {
				panic(err)
			}
			var back wireOrder
			if err := xml.Unmarshal(out, &back); err != nil { // 下一个系统再解析回来
				panic(err)
			}
			viaXML += back.ID + back.Amount
		}
		dXML := time.Since(t0)

		ratio := float64(dXML) / float64(dDirect)
		ratios = append(ratios, ratio)
		fmt.Printf("round=%d n=%d direct=%s xml_roundtrip=%s ratio=%.1f checksum=%d/%d\n",
			round, n, dDirect, dXML, ratio, direct, viaXML)
	}
	sort.Float64s(ratios)
	fmt.Printf("median_ratio=%.1f min=%.1f max=%.1f\n", ratios[len(ratios)/2], ratios[0], ratios[len(ratios)-1])
}
