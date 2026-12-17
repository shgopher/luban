package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	f, err := os.Open("cover.out")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer f.Close()

	var covered, total int
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		n, e1 := strconv.Atoi(fields[1])
		c, e2 := strconv.Atoi(fields[2])
		if e1 != nil || e2 != nil {
			continue
		}
		total += n
		if c > 0 {
			covered += n
		}
	}
	if total == 0 {
		fmt.Println("gate: FAIL (no statements)")
		os.Exit(1)
	}
	pct := float64(covered) / float64(total) * 100
	min := 80.0
	if len(os.Args) > 1 {
		min, _ = strconv.ParseFloat(os.Args[1], 64)
	}
	fmt.Printf("TOTAL %.1f%% (%d/%d)\n", pct, covered, total)
	if pct < min {
		fmt.Printf("gate: FAIL (%.1f%% < %.0f%%)\n", pct, min)
		os.Exit(1)
	}
	fmt.Printf("gate: PASS (>= %.0f%%)\n", min)
}
