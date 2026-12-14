package main

// 生产版：在两台真实机器上量出「严格一致不可实现」的两个物理证据。
//  1) 本机 -> 远程的 TCP 往返时延（RTT）：证明传播不是瞬时的；
//  2) 远程 wall clock 读数落在本机 [t0,t1] 区间内，区间宽度约等于 RTT：
//     证明「哪个写更近」的物理时间无法被精确比较。
// 只做只读测量：不创建进程 / 容器，不修改任何系统配置，跑完即结束，无需回滚。

import (
	"flag"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func rttOnce(addr string, timeout time.Duration) (float64, error) {
	t := time.Now()
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return 0, err
	}
	conn.Close()
	return float64(time.Since(t).Microseconds()) / 1000.0, nil // ms
}

func remoteClock(sshHost string) (string, error) {
	out, err := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8",
		"root@"+sshHost, "date", "+%s.%N").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func main() {
	addr := flag.String("addr", "", "被测 TCP 地址 host:port")
	sshHost := flag.String("sshhost", "", "可读 wall clock 的远程主机")
	n := flag.Int("n", 5, "RTT 采样次数")
	fail := flag.String("fail", "", "失败路径：refused / timeout")
	flag.Parse()

	if *fail != "" {
		var target string
		switch *fail {
		case "refused":
			target = "127.0.0.1:1" // 本机必定没有监听的端口
		case "timeout":
			target = "192.0.2.1:22" // TEST-NET-1，保留地址，不可达
		default:
			fmt.Println("未知失败路径")
			return
		}
		t := time.Now()
		_, err := rttOnce(target, 600*time.Millisecond)
		elapsed := float64(time.Since(t).Microseconds()) / 1000.0
		if err != nil {
			fmt.Printf("失败路径 %s -> %s：%.1f ms 后报错：%v\n", *fail, target, elapsed, err)
		} else {
			fmt.Printf("失败路径 %s -> %s：意外连通，耗时 %.1f ms\n", *fail, target, elapsed)
		}
		return
	}

	if *addr == "" {
		fmt.Println("需要 -addr host:port")
		return
	}

	fmt.Printf("被测地址：%s  采样 %d 次\n", *addr, *n)
	ds := make([]float64, 0, *n)
	for i := 0; i < *n; i++ {
		d, err := rttOnce(*addr, 3*time.Second)
		if err != nil {
			fmt.Printf("  第 %d 次：失败 %v\n", i+1, err)
			continue
		}
		ds = append(ds, d)
		fmt.Printf("  第 %d 次：%.3f ms\n", i+1, d)
	}
	if len(ds) == 0 {
		fmt.Println("所有采样失败")
		return
	}
	min, max, sum := ds[0], ds[0], 0.0
	for _, d := range ds {
		if d < min {
			min = d
		}
		if d > max {
			max = d
		}
		sum += d
	}
	avg := sum / float64(len(ds))
	fmt.Printf("RTT：最小 %.3f / 平均 %.3f / 最大 %.3f ms\n", min, avg, max)
	fmt.Printf("单向传播下界 >= RTT/2 = %.3f ms（严格一致要求这个值为 0）\n", min/2)

	if *sshHost == "" {
		return
	}
	// 用中点法夹出远程 wall clock 读数对应的真实时刻区间。
	t0 := time.Now().UnixNano()
	rc, err := remoteClock(*sshHost)
	if err != nil {
		fmt.Printf("读取远程时钟失败：%v\n", err)
		return
	}
	t1 := time.Now().UnixNano()
	parts := strings.Split(rc, ".")
	sec, _ := strconv.ParseInt(parts[0], 10, 64)
	frac := ""
	if len(parts) > 1 {
		frac = parts[1]
	}
	for len(frac) < 9 {
		frac += "0"
	}
	nsec, _ := strconv.ParseInt(frac, 10, 64)
	remoteNS := sec*1e9 + nsec
	windowMS := float64(t1-t0) / 1e6
	fmt.Printf("\n远程 wall clock 读数：%s（root@%s）\n", rc, *sshHost)
	fmt.Printf("本机夹逼区间：[%d, %d]，宽度 %.3f ms\n", t0, t1, windowMS)
	fmt.Printf("远程 wall clock - 本机区间中点：%+8.3f ms（两端对「现在」的读数差）\n", float64(remoteNS-(t0+t1)/2)/1e6)
	fmt.Printf("该读数是本机在 ssh 往返中得到的，读数时刻落在区间内某点，宽度 %.3f ms；\n", windowMS)
	fmt.Printf("区间宽度就是这次比较的不确定度：两个写若相隔小于它，物理时间判定不了谁更近。\n")
}
