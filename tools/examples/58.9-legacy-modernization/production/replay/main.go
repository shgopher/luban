package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type row struct {
	Req    string `json:"req"`
	Amount int    `json:"amount"`
	Vip    bool   `json:"vip"`
	Price  int    `json:"price"`
}

func call(c *http.Client, base string, r row) (int, string, error) {
	url := fmt.Sprintf("%s/price?req=%s&amount=%d&vip=%v", base, r.Req, r.Amount, r.Vip)
	resp, err := c.Get(url)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Price int `json:"price"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, "", err
	}
	return body.Price, resp.Header.Get("X-Source"), nil
}

func main() {
	mode := flag.String("mode", "check", "record 从旧系统录快照；check 回放核对")
	target := flag.String("target", "http://luban589-edge:8080", "要请求的服务地址")
	casesFile := flag.String("cases", "cases.tsv", "12 组输入用例")
	goldenFile := flag.String("golden", "golden.jsonl", "黄金快照文件")
	flag.Parse()
	client := &http.Client{Timeout: 2 * time.Second}

	if *mode == "record" {
		f, err := os.Open(*casesFile)
		if err != nil {
			fmt.Println("打不开用例:", err)
			os.Exit(1)
		}
		defer f.Close()
		out, _ := os.Create(*goldenFile)
		defer out.Close()
		n := 0
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			p := strings.Split(sc.Text(), "\t")
			if len(p) < 3 {
				continue
			}
			var r row
			r.Req, r.Vip = p[0], p[2] == "true"
			fmt.Sscanf(p[1], "%d", &r.Amount)
			got, _, err := call(client, *target, r)
			if err != nil {
				fmt.Println("录快照失败:", r.Req, err)
				os.Exit(1)
			}
			r.Price = got
			b, _ := json.Marshal(r)
			fmt.Fprintln(out, string(b))
			fmt.Println(string(b))
			n++
		}
		fmt.Printf("已从旧系统录下 %d 条黄金快照 -> %s\n", n, *goldenFile)
		return
	}

	data, err := os.ReadFile(*goldenFile)
	if err != nil {
		fmt.Println("读不到快照:", err)
		os.Exit(1)
	}
	var rows []row
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var r row
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			fmt.Println("快照行解析失败:", line)
			os.Exit(1)
		}
		rows = append(rows, r)
	}
	ok, legacyN, modernN := 0, 0, 0
	for _, r := range rows {
		got, src, err := call(client, *target, r)
		if err != nil {
			fmt.Printf("  失败 %s: %v\n", r.Req, err)
			continue
		}
		if src == "legacy" {
			legacyN++
		} else if src == "modern" {
			modernN++
		}
		if got == r.Price {
			ok++
		} else {
			fmt.Printf("  漂移 %s: 快照=%d 现在=%d (source=%s)\n", r.Req, r.Price, got, src)
		}
	}
	fmt.Printf("快照核对: %d/%d 一致 (legacy=%d modern=%d)\n", ok, len(rows), legacyN, modernN)
	if ok != len(rows) {
		os.Exit(1)
	}
}