package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var hunkHead = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)

// part 读 @@ -a,b +c,d @@ 里的 b / d；省略 ",n" 时 Git 约定这一段是 1 行。
func part(s string) int {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return n
}

func main() {
	for _, name := range []string{"f1", "f2", "f3", "f4"} {
		b, err := os.ReadFile("testdata/" + name + ".patch")
		if err != nil {
			panic(err)
		}
		places, lines, sum := 0, 0.0, 0.0
		for _, ln := range strings.Split(string(b), "\n") {
			m := hunkHead.FindStringSubmatch(ln)
			if m == nil {
				continue
			}
			del, add := part(m[1]), part(m[2])
			n := float64(del) // 替换算 1 行：取增删的较大值
			if add > del {
				n = float64(add)
			}
			places++
			lines += n
			sum += math.Log2(n + 1)
		}
		fmt.Printf("%s 处数=%d 修改行=%.0f 伤害值=%.2f\n", name, places, lines, sum)
	}
}
