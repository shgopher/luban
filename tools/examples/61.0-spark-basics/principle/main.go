// 原理版：把 Spark WordCount 的 map → shuffle → reduce 三步用 Go 手写出来。
// 不依赖 Spark，go run main.go 即可；输入与生产版同一份 words.txt。
package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
)

func main() {
	path := "data/words.txt"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()

	// map 阶段：每行拆词，产出 (word, 1) 键值对
	type kv struct {
		word string
		n    int
	}
	var mapped []kv
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		for _, w := range strings.Split(sc.Text(), " ") {
			if w != "" {
				mapped = append(mapped, kv{w, 1})
			}
		}
	}

	// shuffle 阶段：按 word 把同一组键值对聚到一起（这里用 map 代替网络重分发）
	shuffled := map[string][]int{}
	for _, p := range mapped {
		shuffled[p.word] = append(shuffled[p.word], p.n)
	}

	// reduce 阶段：对每组求和
	counts := map[string]int{}
	for word, vals := range shuffled {
		sum := 0
		for _, v := range vals {
			sum += v
		}
		counts[word] = sum
	}

	// 排序输出，和生产版对齐
	words := make([]string, 0, len(counts))
	for w := range counts {
		words = append(words, w)
	}
	sort.Strings(words)
	fmt.Println("=== map 出的键值对总数 ===", len(mapped))
	for _, w := range words {
		fmt.Printf("WORDCOUNT\t%s\t%d\n", w, counts[w])
	}
}
