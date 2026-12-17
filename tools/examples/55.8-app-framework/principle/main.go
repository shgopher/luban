// 55.8 应用框架 · 原理版
// 纯标准库：七步启动 + 三段式选项 + 串行/并行退出 + 超时兜底。
//
// 跑法（在 principle 目录下）：
//   go build -o app . && ./app -config config.json
// 然后另开终端：kill -TERM <pid>
// 或直接看 README 里的一键脚本。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const version = "order-api v1.8.0"

// Options 是三段式选项：Flags（Parse 注册）→ Complete（补默认值）→ Validate（校验）。
type Options struct {
	configFile string
	addr       string
	logLevel   string
	timeout    time.Duration
	serial     bool
	version    bool
	failAt     string

	set map[string]bool // 记录哪些 flag 被显式传过，用来实现 flag > env > file > 默认值
}

func (o *Options) Parse(args []string) error {
	fs := flag.NewFlagSet("order-api", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&o.configFile, "config", "", "JSON 配置文件路径")
	fs.StringVar(&o.addr, "addr", "", "监听地址 host:port（覆盖文件与环境变量）")
	fs.StringVar(&o.logLevel, "log-level", "", "日志级别 debug/info/warn/error")
	fs.DurationVar(&o.timeout, "timeout", 0, "退出总预算，例如 150ms")
	fs.BoolVar(&o.serial, "serial", false, "串行执行退出 hook（按注册顺序）")
	fs.BoolVar(&o.version, "version", false, "打印版本后退出")
	fs.StringVar(&o.failAt, "fail-at", "", "演示用：让指定组件装配失败")
	if err := fs.Parse(args); err != nil {
		return err
	}
	o.set = map[string]bool{}
	fs.Visit(func(f *flag.Flag) { o.set[f.Name] = true })
	return nil
}

func (o *Options) PrintVersionIfRequested() bool {
	if !o.version {
		return false
	}
	fmt.Println(version)
	return true
}

type fileConfig struct {
	Addr              string `json:"addr"`
	LogLevel          string `json:"log_level"`
	ShutdownTimeoutMS int    `json:"shutdown_timeout_ms"`
}

// ReadConfig 按「默认值 < 文件 < 环境变量 < flag」合并配置。
func (o *Options) ReadConfig() error {
	var fc fileConfig
	if o.configFile != "" {
		raw, err := os.ReadFile(o.configFile)
		if err != nil {
			return fmt.Errorf("读配置文件: %w", err)
		}
		if err := json.Unmarshal(raw, &fc); err != nil {
			return fmt.Errorf("解析配置 JSON: %w", err)
		}
	}
	if fc.Addr != "" && !o.set["addr"] {
		o.addr = fc.Addr
	}
	if fc.LogLevel != "" && !o.set["log-level"] {
		o.logLevel = fc.LogLevel
	}
	if fc.ShutdownTimeoutMS > 0 && !o.set["timeout"] {
		o.timeout = time.Duration(fc.ShutdownTimeoutMS) * time.Millisecond
	}
	if v := os.Getenv("APP_ADDR"); v != "" && !o.set["addr"] {
		o.addr = v
	}
	if v := os.Getenv("APP_LOG_LEVEL"); v != "" && !o.set["log-level"] {
		o.logLevel = v
	}
	if v := os.Getenv("APP_SHUTDOWN_TIMEOUT_MS"); v != "" && !o.set["timeout"] {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("APP_SHUTDOWN_TIMEOUT_MS 不是整数: %w", err)
		}
		o.timeout = time.Duration(n) * time.Millisecond
	}
	return nil
}

// Complete 补默认值：可能依赖其它字段或环境，必须在 Validate 之前、所有来源合并之后。
func (o *Options) Complete() error {
	if o.addr == "" {
		o.addr = "127.0.0.1:18088"
	}
	if o.logLevel == "" {
		o.logLevel = "info"
	}
	if o.timeout == 0 {
		o.timeout = 1500 * time.Millisecond
	}
	return nil
}

// Validate 一次性聚合所有错误，且发生在装配（建连接池/监听端口）之前。
func (o *Options) Validate() error {
	var errs []error
	host, portStr, err := net.SplitHostPort(o.addr)
	if err != nil || host == "" {
		errs = append(errs, fmt.Errorf("addr %q 不是 host:port", o.addr))
	} else if port, err := strconv.Atoi(portStr); err != nil || port < 1 || port > 65535 {
		errs = append(errs, fmt.Errorf("addr %q 的端口必须在 1-65535", o.addr))
	}
	switch o.logLevel {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("log-level %q 只能是 debug/info/warn/error", o.logLevel))
	}
	if o.timeout < 10*time.Millisecond || o.timeout > 5*time.Second {
		errs = append(errs, fmt.Errorf("timeout %s 必须在 10ms-5s 之间", o.timeout))
	}
	switch o.failAt {
	case "", "db", "store", "http":
	default:
		errs = append(errs, fmt.Errorf("fail-at %q 只能是 db/store/http", o.failAt))
	}
	return errors.Join(errs...)
}

type hook struct {
	name string
	cost time.Duration
}

type App struct {
	start  time.Time
	opts   *Options
	hooks  []hook
	logger bool
}

func (a *App) logf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("[%6.1fms] %s\n", float64(time.Since(a.start))/float64(time.Millisecond), msg)
}

// Run 是模板方法：七步顺序固定，业务只填「第 7 步怎么跑」和退出 hook。
func (a *App) Run(args []string) int {
	// 1 解析参数
	if err := a.opts.Parse(args); err != nil {
		a.logf("phase 1/7 parse flags failed: %v", err)
		return 2
	}
	a.logf("phase 1/7 parse flags ok")

	// 2 版本短路：--version 不读配置、不连任何组件
	if a.opts.PrintVersionIfRequested() {
		return 0
	}
	a.logf("phase 2/7 version check ok (%s)", version)

	// 3 读配置
	if err := a.opts.ReadConfig(); err != nil {
		a.logf("phase 3/7 read config failed: %v", err)
		return 1
	}
	a.logf("phase 3/7 read config ok")

	// 4 补默认值
	if err := a.opts.Complete(); err != nil {
		a.logf("phase 4/7 complete failed: %v", err)
		return 1
	}
	a.logf("phase 4/7 complete defaults ok (addr=%s timeout=%s)", a.opts.addr, a.opts.timeout)

	// 5 校验
	if err := a.opts.Validate(); err != nil {
		a.logf("phase 5/7 validate failed: %v", err)
		return 1
	}
	a.logf("phase 5/7 validate ok")

	// 6 初始化日志：参数来自配置，所以必须在配置之后、组件之前
	a.logger = true
	a.logf("phase 6/7 init logger ok (level=%s)", a.opts.logLevel)

	// 7 装配并运行：DB → store → 路由 → HTTP Server
	a.logf("phase 7/7 assemble db -> store -> http server")
	if a.opts.failAt != "" {
		a.logf("phase 7/7 assemble failed at %s", a.opts.failAt)
		return 1
	}
	// hook 按「先注册先执行（串行）」排成正确的关闭顺序：停入口 → 刷日志 → 关 DB
	a.hooks = []hook{
		{name: "drain-http", cost: 80 * time.Millisecond},
		{name: "sync-log", cost: 400 * time.Millisecond},
		{name: "close-db", cost: 30 * time.Millisecond},
	}
	a.logf("phase 7/7 business running, pid=%d; send SIGTERM to stop", os.Getpid())
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	signal.Stop(sigCh)
	mode := "parallel"
	if a.opts.serial {
		mode = "serial"
	}
	a.logf("received %s; shutdown mode=%s timeout=%s", sig, mode, a.opts.timeout)
	return a.shutdown()
}

func (a *App) shutdown() int {
	startShutdown := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), a.opts.timeout)
	defer cancel()

	var done atomic.Int32
	runHook := func(i int, h hook) {
		a.logf("hook %d start %s", i, h.name)
		time.Sleep(h.cost)
		done.Add(1)
		a.logf("hook %d done %s (cost=%s)", i, h.name, h.cost)
	}

	allDone := make(chan struct{})
	go func() {
		if a.opts.serial {
			for i, h := range a.hooks {
				runHook(i, h)
			}
		} else {
			var wg sync.WaitGroup
			for i, h := range a.hooks {
				wg.Add(1)
				go func() { defer wg.Done(); runHook(i, h) }()
			}
			wg.Wait()
		}
		close(allDone)
	}()

	elapsed := func() float64 { return float64(time.Since(startShutdown)) / float64(time.Millisecond) }
	select {
	case <-allDone:
		a.logf("shutdown=ok hooks_done=%d/%d elapsed=%.1fms exit=0", done.Load(), len(a.hooks), elapsed())
		return 0
	case <-ctx.Done():
		a.logf("shutdown=timeout hooks_done=%d/%d elapsed=%.1fms exit=1", done.Load(), len(a.hooks), elapsed())
		return 1
	}
}

func main() {
	app := &App{start: time.Now(), opts: &Options{}}
	os.Exit(app.Run(os.Args[1:]))
}