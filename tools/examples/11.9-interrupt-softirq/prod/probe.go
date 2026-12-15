package main

// 真实 Linux 观测探针：从 /proc 读两次，算增量，不造数字。
// 用法：go run probe.go [间隔秒数，默认 3]

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

func fields(path string, prefix string, n int) []uint64 {
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open %s: %v\n", path, err)
		os.Exit(1)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if prefix == "" || strings.HasPrefix(line, prefix) {
			parts := strings.Fields(line)
			out := make([]uint64, 0, n)
			for i := 1; i < len(parts) && i <= n; i++ {
				v, _ := strconv.ParseUint(parts[i], 10, 64)
				out = append(out, v)
			}
			return out
		}
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "scan %s: %v\n", path, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "no line %q in %s\n", prefix, path)
	os.Exit(2)
	return nil
}

func softirqs() map[string]uint64 {
	out := map[string]uint64{}
	f, err := os.Open("/proc/softirqs")
	if err != nil {
		fmt.Fprintf(os.Stderr, "open /proc/softirqs: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Fields(sc.Text())
		if len(p) < 2 || !strings.HasSuffix(p[0], ":") {
			continue
		}
		v, _ := strconv.ParseUint(p[1], 10, 64)
		out[strings.TrimSuffix(p[0], ":")] = v
	}
	return out
}

func permille(a, b uint64) uint64 {
	if b == 0 {
		return 0
	}
	return a * 1000 / b
}

func main() {
	sec := 3
	if len(os.Args) > 1 {
		if v, err := strconv.Atoi(os.Args[1]); err == nil && v > 0 {
			sec = v
		}
	}
	pretty := "unknown"
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				pretty = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
			}
		}
	}
	kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")

	st1 := fields("/proc/stat", "cpu ", 10)
	si1 := softirqs()
	time.Sleep(time.Duration(sec) * time.Second)
	st2 := fields("/proc/stat", "cpu ", 10)
	si2 := softirqs()

	names := []string{"user", "nice", "system", "idle", "iowait", "irq", "softirq", "steal", "guest", "guest_nice"}
	var total, busy uint64
	parts := make([]string, 0, 8)
	for i := 0; i < 8 && i < len(st1) && i < len(st2); i++ {
		d := st2[i] - st1[i]
		total += d
		if i != 3 && i != 4 {
			busy += d
		}
		parts = append(parts, fmt.Sprintf("%s=%d", names[i], d))
	}
	fmt.Printf("ENV os=%q kernel=%s interval=%ds\n", pretty, strings.TrimSpace(string(kernel)), sec)
	fmt.Printf("STAT delta %s\n", strings.Join(parts, " "))
	fmt.Printf("CPU total=%d busy=%d used=%d‰ si=%d‰ wa=%d‰ st=%d‰\n",
		total, busy, permille(busy, total), permille(st2[6]-st1[6], total),
		permille(st2[4]-st1[4], total), permille(st2[7]-st1[7], total))

	keys := make([]string, 0, len(si2))
	for k := range si2 {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	deltas := []string{}
	for _, k := range keys {
		if d := si2[k] - si1[k]; d > 0 {
			deltas = append(deltas, fmt.Sprintf("%s+%d", k, d))
		}
	}
	fmt.Printf("SOFTIRQ delta %s\n", strings.Join(deltas, " "))

	f, _ := os.Open("/proc/interrupts")
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() && n < 5 {
		line := sc.Text()
		if len(line) > 0 && (line[0] >= '0' && line[0] <= '9') {
			fmt.Printf("IRQ %s\n", strings.Join(strings.Fields(line), " "))
			n++
		}
	}
	if f != nil {
		f.Close()
	}
	load, _ := os.ReadFile("/proc/loadavg")
	lp := strings.Fields(string(load))
	if len(lp) >= 3 {
		fmt.Printf("LOAD %s %s %s\n", lp[0], lp[1], lp[2])
	}
}
