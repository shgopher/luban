// 生产版：读真实 CSV 评分卡 + sha256 锁的判定门禁。标准库实现，可抄可验可退。
// 用法：
//   go run . -csv scorecard.csv -lock scorecard.sha256 -mode report  # 打印逐项判定
//   go run . -csv scorecard.csv -lock scorecard.sha256 -mode gate    # 有冲突/篡改则非零退出
//   go run . -csv scorecard.csv -lock scorecard.sha256 -mode seal    # 改完 CSV 重新封存锁（回滚用）
// 退出码：0 通过 / 1 申报与判据冲突 / 2 CSV 行或分数非法 / 3 sha256 锁不匹配。
package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Cap struct {
	Name     string
	D, C, K  int
	Declared string
}

func classify(d, c, k int) (int, string) {
	if d < 0 || d > 2 || c < 0 || c > 2 || k < 0 || k > 2 {
		return 0, "ERR"
	}
	s := d + c + k
	switch {
	case s >= 4:
		return s, "自建"
	case s >= 2:
		return s, "混合"
	default:
		return s, "买"
	}
}

// hashFile 读文件原始字节算 sha256；判据锁的是字节，不是含义。
func hashFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func readCSV(path string) ([]Cap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	var caps []Cap
	for i, row := range rows {
		if i == 0 {
			continue // 表头
		}
		if len(row) != 5 {
			return nil, fmt.Errorf("行 %d 有 %d 列，应为 5 列", i+1, len(row))
		}
		d, e1 := strconv.Atoi(row[1])
		c, e2 := strconv.Atoi(row[2])
		k, e3 := strconv.Atoi(row[3])
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, fmt.Errorf("行 %d 分数不是整数", i+1)
		}
		caps = append(caps, Cap{Name: row[0], D: d, C: c, K: k, Declared: row[4]})
	}
	return caps, nil
}

func main() {
	csvPath := flag.String("csv", "scorecard.csv", "评分卡 CSV 路径")
	lockPath := flag.String("lock", "scorecard.sha256", "sha256 锁路径")
	mode := flag.String("mode", "report", "report / gate / seal")
	flag.Parse()

	got, err := hashFile(*csvPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "CSV 读取失败：%v\n", err)
		os.Exit(2)
	}

	if *mode == "seal" {
		if err := os.WriteFile(*lockPath, []byte(got+"\n"), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "写锁失败：%v\n", err)
			os.Exit(2)
		}
		fmt.Printf("已封存 %s：%s\n", *csvPath, got)
		return
	}

	lockBytes, err := os.ReadFile(*lockPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "锁读取失败：%v\n", err)
		os.Exit(3)
	}
	want := strings.TrimSpace(string(lockBytes))
	if want != got {
		fmt.Fprintf(os.Stderr, "锁不匹配：锁=%s 实际=%s\n", want, got)
		os.Exit(3)
	}

	caps, err := readCSV(*csvPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "CSV 非法：%v\n", err)
		os.Exit(2)
	}

	counts := map[string]int{"自建": 0, "混合": 0, "买": 0}
	conflicts := 0
	fmt.Println("能力       差异化 变更 合规 总分 判据结论 部门申报 冲突")
	for _, cap := range caps {
		s, verdict := classify(cap.D, cap.C, cap.K)
		if verdict == "ERR" {
			fmt.Fprintf(os.Stderr, "分数越界：%s\n", cap.Name)
			os.Exit(2)
		}
		counts[verdict]++
		clash := verdict != cap.Declared
		tag := "否"
		if clash {
			tag = "是"
			conflicts++
		}
		fmt.Printf("%-10s %d      %d    %d    %d    %-8s %-8s %s\n",
			cap.Name, cap.D, cap.C, cap.K, s, verdict, cap.Declared, tag)
	}
	fmt.Println("---")
	fmt.Printf("分布：自建=%d 混合=%d 买=%d\n", counts["自建"], counts["混合"], counts["买"])
	fmt.Printf("冲突信号=%d\n", conflicts)

	if *mode == "gate" && conflicts > 0 {
		fmt.Fprintf(os.Stderr, "门禁拒绝：%d 条申报与判据冲突\n", conflicts)
		os.Exit(1)
	}
	fmt.Printf("门禁通过（mode=%s）\n", *mode)
}
