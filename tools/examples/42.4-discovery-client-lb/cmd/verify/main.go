// 一键复跑：启动真实注册中心 + 三个真实 gRPC 服务，打出注册/发现/摘除/故障的回显。
// 用法：ETCD_BIN=/path/to/etcd go run ./cmd/verify
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"luban424/balancer"
	"luban424/client"
	"luban424/registry"
)

type proc struct {
	cmd  *exec.Cmd
	addr string
	log  *os.File
}

var (
	registryKind string
	registryProc *exec.Cmd
	registryLog  *os.File
	servers      []*proc
	tmpDir       string
)

func main() {
	fmt.Println("=== 42.4 服务发现与客户端负载均衡：真实组件复跑 ===")
	fmt.Printf("Go %s / %s %s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	registryKind = "etcd"
	if len(os.Args) > 1 && os.Args[1] == "consul" {
		registryKind = "consul"
	}
	if err := os.MkdirAll(".cache", 0o755); err != nil {
		panic(err)
	}
	defer cleanup()

	var reg registry.Registry
	if registryKind == "etcd" {
		reg = startEtcd()
	} else {
		reg = startConsul()
	}
	fmt.Printf("注册中心：%s\n", reg.Name())

	switch registryKind {
	case "etcd":
		runEtcdScenarios(reg)
	case "consul":
		runConsulScenarios(reg)
	}
	fmt.Println("=== 完成 ===")
}

func startEtcd() registry.Registry {
	bin := os.Getenv("ETCD_BIN")
	if bin == "" {
		bin = "/tmp/luban424-bin/etcd-v3.5.16-darwin-arm64/etcd"
	}
	tmpDir, _ = os.MkdirTemp("", "luban424-etcd-")
	args := []string{
		"--data-dir", tmpDir,
		"--listen-client-urls", "http://127.0.0.1:2379",
		"--advertise-client-urls", "http://127.0.0.1:2379",
		"--listen-peer-urls", "http://127.0.0.1:2380",
		"--initial-advertise-peer-urls", "http://127.0.0.1:2380",
		"--initial-cluster", "default=http://127.0.0.1:2380",
	}
	registryLog, _ = os.Create(".cache/etcd.log")
	registryProc = exec.Command(bin, args...)
	registryProc.Stdout = registryLog
	registryProc.Stderr = registryLog
	if err := registryProc.Start(); err != nil {
		panic(err)
	}
	return dialRegistry("etcd")
}

func dialRegistry(kind string) registry.Registry {
	deadline := time.Now().Add(20 * time.Second)
	for {
		var reg registry.Registry
		var err error
		if kind == "etcd" {
			reg, err = registry.NewEtcd([]string{"127.0.0.1:2379"})
		} else {
			reg, err = registry.NewConsul("http://127.0.0.1:8500")
		}
		if err == nil {
			return reg
		}
		if time.Now().After(deadline) {
			panic(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func dialConsul() registry.Registry {
	for i := 0; i < 60; i++ {
		reg, err := registry.NewConsul("http://127.0.0.1:8500")
		if err == nil {
			return reg
		}
		time.Sleep(300 * time.Millisecond)
	}
	panic("consul 未就绪")
}

func view(reg registry.Registry) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	bs, err := reg.List(ctx)
	if err != nil {
		return "ERR " + err.Error()
	}
	return registry.FormatAddrs(bs)
}

func waitCount(reg registry.Registry, want int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		bs, err := reg.List(ctx)
		cancel()
		if err == nil && len(bs) == want {
			return
		}
		if time.Now().After(deadline) {
			panic(fmt.Sprintf("等待 %d 个实例超时，当前 %v / %v", want, bs, err))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func newClient(policy string) *client.Client {
	c, err := client.New(currentRegistry(), policy)
	if err != nil {
		panic(err)
	}
	time.Sleep(600 * time.Millisecond) // 等子连接 Ready
	return c
}

var regGlobal registry.Registry

func currentRegistry() registry.Registry { return regGlobal }

func printView(label string, c *client.Client) {
	bs, stale, updates := c.View()
	fmt.Printf("%s view=%s stale=%v updates=%d\n", label, registry.FormatAddrs(bs), stale, updates)
}

func printLoad(label string, r client.LoadResult) {
	fmt.Printf("%s ok=%d failed=%d p50=%v p99=%v\n", label, r.OK, r.Failed, r.P50, r.P99)
	stats := balancer.Stats()
	keys := map[string]bool{}
	for k := range r.Counts {
		keys[k] = true
	}
	for k := range stats {
		keys[k] = true
	}
	list := make([]string, 0, len(keys))
	for k := range keys {
		list = append(list, k)
	}
	sort.Strings(list)
	for _, k := range list {
		parts := []string{fmt.Sprintf("%s picks=%d", k, r.Counts[k])}
		if v, ok := stats[k]; ok {
			parts = append(parts, fmt.Sprintf("select=%d connect_fail=%d", v.Picks, v.Failures))
		}
		fmt.Println("   " + strings.Join(parts, " "))
	}
}

func signal(p *proc, sig os.Signal) {
	if p != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Signal(sig)
	}
}

func runEtcdScenarios(reg registry.Registry) {
	regGlobal = reg
	fmt.Println("--- 1 注册与发现 ---")
	startServer("18081", 2, "az1")
	startServer("18082", 5, "az2")
	startServer("18083", 12, "az3")
	waitCount(reg, 3, 8*time.Second)
	fmt.Println("etcd keys:", viewKeys())

	fmt.Println("--- 2 开环轮询 vs 闭环 P2C，各 300 次一元调用 ---")
	balancer.ResetStats()
	rr := newClient("round_robin")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	rrRes := rr.Load(ctx, 300)
	fmt.Printf("first-error=%s\n", rrRes.LastErr)
	printLoad("round_robin", rrRes)
	rr.Close()
	cancel()
	time.Sleep(2 * time.Second) // 让历史反馈归零，下一组从头计

	balancer.ResetStats()
	p2c := newClient("p2c")
	ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Second)
	printLoad("p2c       ", p2c.Load(ctx2, 300))
	cancel2()

	fmt.Println("--- 3 优雅下线：SIGTERM -> 反注册 ---")
	signal(servers[2], syscall.SIGTERM)
	printView("just-after-SIGTERM", p2c)
	deadline := time.Now().Add(4 * time.Second)
	for {
		bs, _, _ := p2c.View()
		if len(bs) == 2 {
			break
		}
		if time.Now().After(deadline) {
			panic("优雅下线后视图没有收敛到 2 个实例")
		}
		time.Sleep(100 * time.Millisecond)
	}
	printView("after-watch", p2c)
	balancer.ResetStats()
	ctx3, cancel3 := context.WithTimeout(context.Background(), 30*time.Second)
	printLoad("p2c-after-graceful", p2c.Load(ctx3, 200))
	cancel3()

	fmt.Println("--- 4 突然死亡：SIGKILL，不反注册，等租约到期 ---")
	startServer("18083", 12, "az3")
	waitCount(reg, 3, 8*time.Second)
	signal(servers[3], syscall.SIGKILL)
	fmt.Printf("t+0s view=%s （进程已死，租约还在）\n", view(reg))
	balancer.ResetStats()
	ctx4, cancel4 := context.WithTimeout(context.Background(), 6*time.Second)
	printLoad("p2c-immediate", p2c.Load(ctx4, 40))
	cancel4()
	waitCount(reg, 2, 14*time.Second)
	fmt.Printf("t+8s view=%s\n", view(reg))
	printView("after-lease-expiry", p2c)

	fmt.Println("--- 5 注册中心停机：客户端拿不到新视图，继续用旧视图 ---")
	inspect := exec.Command("kill", "-STOP", fmt.Sprint(registryProc.Process.Pid))
	_ = inspect.Run() // 冻结 etcd 进程，模拟不可达
	time.Sleep(1 * time.Second)
	balancer.ResetStats()
	ctx5, cancel5 := context.WithTimeout(context.Background(), 8*time.Second)
	regDown := p2c.Load(ctx5, 50)
	fmt.Printf("first-error=%s\n", regDown.LastErr)
	printLoad("p2c-registry-down", regDown)
	cancel5()
	printView("registry-down", p2c)
	_ = exec.Command("kill", "-CONT", fmt.Sprint(registryProc.Process.Pid)).Run()
	waitCount(reg, 2, 10*time.Second)
	time.Sleep(1 * time.Second)
	printView("registry-back", p2c)

	fmt.Println("--- 6 长流黏连：一条 stream vs 每次新 stream ---")
	balancer.ResetStats()
	fmt.Println("one-stream ", counts(p2c.Stream(context.Background(), true, 100)))
	balancer.ResetStats()
	fmt.Println("new-stream ", counts(p2c.Stream(context.Background(), false, 100)))
	p2c.Close()
}

func runConsulScenarios(reg registry.Registry) {
	regGlobal = reg
	fmt.Println("--- Consul 第二套实现：HTTP 注册 + blocking query ---")
	startServer("18081", 2, "az1")
	startServer("18082", 12, "az3")
	waitCount(reg, 2, 12*time.Second)
	fmt.Println("consul view:", view(reg))
	balancer.ResetStats()
	c := newClient("p2c")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	printLoad("consul-p2c", c.Load(ctx, 100))
	cancel()
	signal(servers[1], syscall.SIGKILL)
	waitCount(reg, 1, 16*time.Second)
	fmt.Println("after-health-check view:", view(reg))
	c.Close()
}

func viewKeys() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	bs, err := regGlobal.List(ctx)
	if err != nil {
		return err.Error()
	}
	keys := make([]string, 0, len(bs))
	for _, b := range bs {
		keys = append(keys, "/luban/42.4/orders/"+b.Addr)
	}
	return strings.Join(keys, " ")
}

func counts(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, m[k]))
	}
	return strings.Join(parts, " ")
}

func startServer(port string, delay int, zone string) *proc {
	bin := ".cache/server"
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	if out, err := build.CombinedOutput(); err != nil {
		panic(fmt.Sprintf("build: %v %s", err, out))
	}
	abs, _ := filepath.Abs(bin)
	addr := "127.0.0.1:" + port
	log, _ := os.Create(filepath.Join(".cache", strings.ReplaceAll(addr, ":", "-")+".log"))
	cmd := exec.Command(abs, "-addr", addr, "-delay", fmt.Sprint(delay), "-zone", zone, "-registry", registryKind)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	p := &proc{cmd: cmd, addr: addr, log: log}
	servers = append(servers, p)
	return p
}

func startConsul() registry.Registry {
	name := "luban424-consul"
	_ = exec.Command("docker", "rm", "-f", name).Run()
	cmd := exec.Command("docker", "run", "--rm", "-d", "--name", name, "-p", "8500:8500",
		"docker.m.daocloud.io/hashicorp/consul:1.20.5", "consul", "agent", "-dev", "-client=0.0.0.0")
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(fmt.Sprintf("启动 consul 失败: %v %s", err, out))
	}
	return dialConsul()
}

func cleanup() {
	for i := len(servers) - 1; i >= 0; i-- {
		if servers[i].cmd.Process != nil {
			_ = servers[i].cmd.Process.Kill()
			_, _ = servers[i].cmd.Process.Wait()
		}
		if servers[i].log != nil {
			_ = servers[i].log.Close()
		}
	}
	if registryProc != nil && registryProc.Process != nil {
		_ = exec.Command("kill", "-CONT", fmt.Sprint(registryProc.Process.Pid)).Run()
		_ = registryProc.Process.Kill()
		_, _ = registryProc.Process.Wait()
	}
	if registryLog != nil {
		_ = registryLog.Close()
	}
	if registryKind == "consul" {
		_ = exec.Command("docker", "rm", "-f", "luban424-consul").Run()
	}
	if tmpDir != "" {
		_ = os.RemoveAll(tmpDir)
	}
}
