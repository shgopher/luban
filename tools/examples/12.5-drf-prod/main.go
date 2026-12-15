// 12.5 生产版：读 Linux cgroup v2 的真实容量，用 DRF 分配，再把份额写成 cgroup 硬限。
// 只创建 / 写入 cgroup 文件；回退时把限额写回 max，不删除任何目录。
// 用法：go build -o drf-prod . && ./drf-prod -config config.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const mib = 1 << 20

type tenant struct {
	Name    string `json:"name"`
	CPUMilli int64 `json:"cpu_milli"` // 每个任务的 CPU，单位：毫核（1000 毫核 = 1 核）
	MemMiB  int64 `json:"mem_mib"`   // 每个任务的内存，单位：MiB
	Backlog int    `json:"backlog"`  // 待分配任务数上限
}

type config struct {
	Root    string   `json:"root"`
	Tenants []tenant `json:"tenants"`
}

type amount struct{ cpu, mem int64 } // cpu 用 quota 微秒 / period；mem 用 MiB

type capacity struct {
	quota, period, memBytes int64
}

func readTrim(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func readCapacity(root string) (capacity, error) {
	c := capacity{}
	cpuMax, err := readTrim(filepath.Join(root, "cpu.max"))
	if err != nil {
		return c, err
	}
	f := strings.Fields(cpuMax)
	if len(f) != 2 || f[0] == "max" {
		return c, fmt.Errorf("cpu.max=%q 未钉死配额：无法计算份额，请先写 quota period", cpuMax)
	}
	if c.quota, err = strconv.ParseInt(f[0], 10, 64); err != nil {
		return c, err
	}
	if c.period, err = strconv.ParseInt(f[1], 10, 64); err != nil {
		return c, err
	}
	memMax, err := readTrim(filepath.Join(root, "memory.max"))
	if err != nil {
		return c, err
	}
	if memMax == "max" {
		return c, fmt.Errorf("memory.max=max 未钉死配额：可用内存会随负载抖动，份额不可比")
	}
	if c.memBytes, err = strconv.ParseInt(memMax, 10, 64); err != nil {
		return c, err
	}
	return c, nil
}

func (c capacity) cpuMicro(t tenant) int64 { return t.CPUMilli * c.period / 1000 }

func (c capacity) fits(total amount, t tenant) bool {
	return total.cpu+c.cpuMicro(t) <= c.quota && total.mem+t.MemMiB <= c.memBytes/mib
}

func (c capacity) share(a amount) float64 {
	cpu := float64(a.cpu) / float64(c.quota)
	mem := float64(a.mem*mib) / float64(c.memBytes)
	if mem > cpu {
		return mem
	}
	return cpu
}

func validate(cfg config, c capacity) error {
	for _, t := range cfg.Tenants {
		if t.Name == "" || t.CPUMilli <= 0 || t.MemMiB <= 0 || t.Backlog <= 0 {
			return fmt.Errorf("配置非法：name/cpu_milli/mem_mib/backlog 都必须为正，收到 %+v", t)
		}
		if c.cpuMicro(t) > c.quota || t.MemMiB > c.memBytes/mib {
			return fmt.Errorf("配置越界：%s 单任务 %d 毫核 / %d MiB 超过可分配 %d 毫核 / %d MiB",
				t.Name, t.CPUMilli, t.MemMiB, c.quota*1000/c.period, c.memBytes/mib)
		}
	}
	return nil
}

func allocate(cfg config, c capacity) (map[string]amount, map[string]int) {
	used := map[string]amount{}
	served := map[string]int{}
	var total amount
	fmt.Println("== DRF 分配（每步只给放得下且主导份额最小者）==")
	for step := 1; step <= 100; step++ {
		pick := -1
		var skipped string
		for i, t := range cfg.Tenants {
			if served[t.Name] >= t.Backlog {
				continue
			}
			if !c.fits(total, t) {
				if skipped == "" {
					skipped = t.Name
				}
				continue
			}
			if pick < 0 || c.share(used[t.Name]) < c.share(used[cfg.Tenants[pick].Name]) {
				pick = i
			}
		}
		if pick < 0 {
			fmt.Printf("  停止：没有任何候选放得下（首个放不下的是 %s）\n", skipped)
			break
		}
		t := cfg.Tenants[pick]
		before := c.share(used[t.Name])
		used[t.Name] = amount{used[t.Name].cpu + c.cpuMicro(t), used[t.Name].mem + t.MemMiB}
		total.cpu += c.cpuMicro(t)
		total.mem += t.MemMiB
		served[t.Name]++
		note := ""
		if skipped != "" {
			note = fmt.Sprintf("（%s 放不下，跳过）", skipped)
		}
		fmt.Printf("  第 %d 步 选中 %s  d %.4f→%.4f  累计 %d 毫核/%d MiB%s\n",
			step, t.Name, before, c.share(used[t.Name]), used[t.Name].cpu*1000/c.period, used[t.Name].mem, note)
	}
	fmt.Println("== 终局份额 ==")
	for _, t := range cfg.Tenants {
		fmt.Printf("  %s %d 个  %d 毫核/%d MiB  d=%.4f\n",
			t.Name, served[t.Name], used[t.Name].cpu*1000/c.period, used[t.Name].mem, c.share(used[t.Name]))
	}
	fmt.Printf("  合计 %d/%d 毫核，%d/%d MiB（剩余 %d MiB 空闲）\n",
		total.cpu*1000/c.period, c.quota*1000/c.period, total.mem, c.memBytes/mib, c.memBytes/mib-total.mem)
	return used, served
}

func writeFile(p, s string) error {
	return os.WriteFile(p, []byte(s), 0o644)
}

func applyLimits(cfg config, c capacity, used map[string]amount) error {
	// cgroup v2 的 subtree_control 一次只能启用一个控制器，逐个写。
	for _, ctrl := range []string{"+cpu", "+memory"} {
		if err := writeFile(filepath.Join(cfg.Root, "cgroup.subtree_control"), ctrl); err != nil {
			return err
		}
	}
	for _, t := range cfg.Tenants {
		dir := filepath.Join(cfg.Root, t.Name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		cpuLimit := fmt.Sprintf("%d %d", used[t.Name].cpu, c.period)
		memLimit := strconv.FormatInt(used[t.Name].mem*mib, 10)
		if err := writeFile(filepath.Join(dir, "cpu.max"), cpuLimit); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(dir, "memory.max"), memLimit); err != nil {
			return err
		}
		backCPU, e1 := readTrim(filepath.Join(dir, "cpu.max"))
		backMem, e2 := readTrim(filepath.Join(dir, "memory.max"))
		if e1 != nil || e2 != nil {
			return fmt.Errorf("回读 %s 失败：%v / %v", t.Name, e1, e2)
		}
		fmt.Printf("  写入 %s：cpu.max=%s，memory.max=%s → 回读 cpu.max=%s，memory.max=%s\n",
			t.Name, cpuLimit, memLimit, backCPU, backMem)
	}
	return nil
}

func loadConfig(path string) (config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return config{}, err
	}
	var cfg config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return config{}, err
	}
	return cfg, nil
}

func worker(cfg config, name string) error {
	dir := filepath.Join(cfg.Root, name)
	if err := writeFile(filepath.Join(dir, "cgroup.procs"), strconv.Itoa(os.Getpid())); err != nil {
		return err
	}
	buf := make([]byte, 4*mib)
	for i := 0; i < len(buf); i += 4096 {
		buf[i] = 1
	}
	cur, _ := readTrim(filepath.Join(dir, "memory.current"))
	stat, _ := readTrim(filepath.Join(dir, "cpu.stat"))
	lines := strings.Split(stat, "\n")
	usage := "?"
	if len(lines) > 0 {
		usage = lines[0]
	}
	fmt.Printf("  worker %s 已移入 %s，memory.current=%s，%s\n", name, dir, cur, usage)
	return nil
}

var sink byte // 防止编译器把“写入页面”优化掉

func oomDemo(cfg config) error {
	dir := filepath.Join(cfg.Root, "oom-demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// 32 MiB 硬限：下面故意申请 48 MiB，由内核在 cgroup 内杀掉进程。
	if err := writeFile(filepath.Join(dir, "memory.max"), strconv.FormatInt(32*mib, 10)); err != nil {
		return err
	}
	// 远端有 4 GiB swap，不把 swap 关掉内核会换页而不 OOM；这里把本 cgroup 的 swap 上限钉为 0。
	if err := writeFile(filepath.Join(dir, "memory.swap.max"), "0"); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, "cgroup.procs"), strconv.Itoa(os.Getpid())); err != nil {
		return err
	}
	before, _ := readTrim(filepath.Join(dir, "memory.events"))
	fmt.Printf("  OOM 前 memory.events：%s\n", strings.ReplaceAll(before, "\n", " | "))
	var blocks [][]byte
	for i := 0; i < 48; i++ {
		b := make([]byte, mib)
		for j := 0; j < len(b); j += 4096 {
			b[j] = 1
			sink ^= b[j]
		}
		blocks = append(blocks, b)
	}
	cur, _ := readTrim(filepath.Join(dir, "memory.current"))
	events, _ := readTrim(filepath.Join(dir, "memory.events"))
	fmt.Printf("  意外：申请了 %d MiB 仍未被 OOM 杀死；memory.current=%s sink=%d events=%s\n",
		len(blocks), cur, sink, strings.ReplaceAll(events, "\n", " | "))
	return nil
}

func rollback(cfg config, c capacity) error {
	for _, t := range cfg.Tenants {
		dir := filepath.Join(cfg.Root, t.Name)
		cpuLimit := "max " + strconv.FormatInt(c.period, 10)
		if err := writeFile(filepath.Join(dir, "cpu.max"), cpuLimit); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(dir, "memory.max"), "max"); err != nil {
			return err
		}
		backCPU, _ := readTrim(filepath.Join(dir, "cpu.max"))
		backMem, _ := readTrim(filepath.Join(dir, "memory.max"))
		fmt.Printf("  回退 %s：cpu.max=%s，memory.max=%s\n", t.Name, backCPU, backMem)
	}
	for _, name := range []string{"oom-demo"} {
		dir := filepath.Join(cfg.Root, name)
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		_ = writeFile(filepath.Join(dir, "cpu.max"), "max "+strconv.FormatInt(c.period, 10))
		_ = writeFile(filepath.Join(dir, "memory.max"), "max")
		_ = writeFile(filepath.Join(dir, "memory.swap.max"), "max")
		backCPU, _ := readTrim(filepath.Join(dir, "cpu.max"))
		backMem, _ := readTrim(filepath.Join(dir, "memory.max"))
		fmt.Printf("  回退 %s：cpu.max=%s，memory.max=%s\n", name, backCPU, backMem)
	}
	fmt.Printf("  已停 worker（进程随命令退出），cgroup 目录保留作审计\n")
	return nil
}

func main() {
	configPath := flag.String("config", "config.json", "配置文件路径")
	workerName := flag.String("worker", "", "内部使用：作为 worker 运行")
	doOOM := flag.Bool("oom", false, "演示内存超限被 OOM 杀死")
	doRollback := flag.Bool("rollback", false, "把配额写回 max")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取配置失败：%v\n", err)
		os.Exit(2)
	}
	c, err := readCapacity(cfg.Root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取容量失败：%v\n", err)
		os.Exit(2)
	}
	if *workerName != "" {
		if err := worker(cfg, *workerName); err != nil {
			fmt.Fprintf(os.Stderr, "worker 失败：%v\n", err)
			os.Exit(2)
		}
		return
	}
	if *doOOM {
		if err := oomDemo(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "OOM 演示失败：%v\n", err)
			os.Exit(2)
		}
		return
	}
	if err := validate(cfg, c); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(2)
	}
	fmt.Printf("== 容量（读自 %s）==\n", cfg.Root)
	fmt.Printf("cpu.max=%d %d → %d 毫核；memory.max=%d → %d MiB\n",
		c.quota, c.period, c.quota*1000/c.period, c.memBytes, c.memBytes/mib)
	for _, t := range cfg.Tenants {
		fmt.Printf("  配置 %s：%d 毫核/%d MiB，backlog=%d\n", t.Name, t.CPUMilli, t.MemMiB, t.Backlog)
	}
	used, served := allocate(cfg, c)
	if err := applyLimits(cfg, c, used); err != nil {
		fmt.Fprintf(os.Stderr, "写入 cgroup 失败：%v\n", err)
		os.Exit(2)
	}
	fmt.Println("== 真实 worker 进入 cgroup ==")
	self, _ := os.Executable()
	for _, t := range cfg.Tenants {
		if served[t.Name] == 0 {
			continue
		}
		cmd := exec.Command(self, "-config", *configPath, "-worker", t.Name)
		out, err := cmd.CombinedOutput()
		fmt.Print(string(out))
		if err != nil {
			fmt.Fprintf(os.Stderr, "worker %s 失败：%v\n", t.Name, err)
			os.Exit(2)
		}
	}
	if *doRollback {
		fmt.Println("== 回退（写回 max，不删目录）==")
		if err := rollback(cfg, c); err != nil {
			fmt.Fprintf(os.Stderr, "回退失败：%v\n", err)
			os.Exit(2)
		}
	}
}
