// Hadoop Streaming 的 mapper / reducer：同一个二进制，用第一个参数区分角色。
// 用法：stream map < input > output 或 stream reduce < sorted > output
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: stream map|reduce")
		os.Exit(2)
	}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	switch os.Args[1] {
	case "map":
		for sc.Scan() {
			for _, w := range strings.Fields(sc.Text()) {
				fmt.Printf("%s\t1\n", w)
			}
		}
	case "reduce":
		cur, sum := "", 0
		flush := func() {
			if cur != "" {
				fmt.Printf("%s\t%d\n", cur, sum)
			}
		}
		for sc.Scan() {
			parts := strings.SplitN(sc.Text(), "\t", 2)
			if len(parts) != 2 {
				continue
			}
			n, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
			if parts[0] != cur {
				flush()
				cur, sum = parts[0], 0
			}
			sum += n
		}
		flush()
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
