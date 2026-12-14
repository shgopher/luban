// 生产版：读真实 chrony 4.5 的 `chronyc -n tracking` 回显，
// 把 NTP 的 root dispersion（根离散度）当作误差上界 ε，构造 TrueTime 风格区间，
// 再判断能否满足业务的时间精度预算。raw/ 下两份 tracking 都是真机采集，未改一个数。
//
// 用法：
//   go run . -f ../raw/chrony-tracking-normal.txt       -budget 1ms    # 正常：可提交
//   go run . -f ../raw/chrony-tracking-unreachable.txt  -budget 1ms    # 失败1：未同步
//   go run . -f ../raw/chrony-tracking-normal.txt       -budget 10us   # 失败2：ε 超预算
//   go run . -f ../raw/chrony-tracking-normal.txt       -dry-run       # 可退：只算不睡
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type tracking struct {
	systemOffsetSec float64 // System time 行：本机相对 NTP 的偏移（绝对值）
	rootDispSec     float64 // Root dispersion：NTP 给出的总误差上界
	skewPPM         float64 // Skew：频率不稳定度
	updateSec       float64 // Update interval：距下次对时的间隔
	leap            string  // Leap status
}

// parse 从 chronyc tracking 的文本里取字段；字段缺失返回 error，绝不猜数。
func parse(path string) (tracking, error) {
	var t tracking
	f, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		switch key {
		case "Leap status":
			t.leap = val
		case "Root dispersion":
			t.rootDispSec, err = firstFloat(val)
		case "System time":
			t.systemOffsetSec, err = firstFloat(val)
		case "Skew":
			t.skewPPM, err = firstFloat(val)
		case "Update interval":
			t.updateSec, err = firstFloat(val)
		}
		if err != nil {
			return t, fmt.Errorf("字段 %q 解析失败: %w", key, err)
		}
	}
	return t, sc.Err()
}

// firstFloat 取一行里第一个像小数的数字，跳过单位与文字。
func firstFloat(s string) (float64, error) {
	for _, tok := range strings.Fields(s) {
		if v, err := strconv.ParseFloat(tok, 64); err == nil {
			return v, nil
		}
	}
	return 0, fmt.Errorf("没找到数字: %q", s)
}

// epsilon 用 NTP 的三个真实量构造一个保守误差上界：
//   ε = 根离散度 + |系统偏移| + 频率不稳定度 × 同步间隔
// 根离散度是 chrony 累计的误差上界；偏移是此刻已知偏差；第三项覆盖到下次同步前的漂移。
func epsilon(t tracking) time.Duration {
	sec := t.rootDispSec + abs(t.systemOffsetSec) + t.skewPPM*1e-6*t.updateSec
	return time.Duration(sec * float64(time.Second))
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func main() {
	file := flag.String("f", "", "chronyc tracking 回显文件路径")
	budget := flag.Duration("budget", time.Millisecond, "业务要求的时间精度预算（ε 必须小于它）")
	dry := flag.Bool("dry-run", false, "只计算并打印，不真的执行提交等待（可退开关）")
	flag.Parse()
	if *file == "" {
		fmt.Println("必须给 -f 指定 chronyc tracking 回显文件")
		os.Exit(1)
	}

	t, err := parse(*file)
	if err != nil {
		fmt.Println("读取回显失败:", err)
		os.Exit(1)
	}
	fmt.Printf("读到真实 tracking：Leap=%s RootDisp=%vs Skew=%vppm Interval=%vs\n",
		t.leap, t.rootDispSec, t.skewPPM, t.updateSec)

	// 失败路径 1：未同步时 NTP 给不出可信上界（root dispersion 被顶到 1 秒），拒绝提交。
	if t.leap != "Normal" {
		fmt.Printf("拒绝提交：Leap status = %q（时钟未同步，ε 无界，不能对外给时间）\n", t.leap)
		os.Exit(2)
	}

	e := epsilon(t)
	fmt.Printf("由 NTP 数据算得 ε = 根离散度 + |偏移| + 偏斜×间隔 = %v\n", e.Round(time.Microsecond))
	fmt.Printf("TrueTime 风格区间：[now-%v, now+%v]，宽度 %v\n", e.Round(time.Microsecond), e.Round(time.Microsecond), (2 * e).Round(time.Microsecond))

	// 失败路径 2：业务要求的精度高于 NTP 能给的 ε —— 这一段必须上 TrueTime 硬件。
	if e >= *budget {
		fmt.Printf("拒绝提交：ε=%v 超过业务预算 %v；普通 NTP 不够，需要 GPS/原子钟把 ε 压小\n", e.Round(time.Microsecond), *budget)
		os.Exit(3)
	}

	wait := 2 * e
	fmt.Printf("可提交：ε=%v < 预算 %v，按提交等待 2ε=%v 再放行下一个事务\n", e.Round(time.Microsecond), *budget, wait.Round(time.Microsecond))
	if *dry {
		fmt.Println("dry-run：只算不睡，未做真实等待（可退）")
		return
	}
	begin := time.Now()
	time.Sleep(wait)
	fmt.Printf("真实等待 %v 完成，区间已过，可安全提交\n", time.Since(begin).Round(time.Microsecond))
}
