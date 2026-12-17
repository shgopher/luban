// 55.8 应用框架 · 生产版：go.uber.org/fx v1.23.0
//
// fx 是 Uber 开源的 Go 应用框架：用依赖注入构造组件，用 fx.Lifecycle 管启动/退出钩子。
// 关键语义（v1.23.0 实测）：
//   - OnStart 按注册顺序执行；任一失败，已启动的组件按注册逆序回滚退出；
//   - OnStop 按注册逆序执行；app.Run() 用 fx.StopTimeout 限时，手动 app.Stop(ctx) 则由 ctx 限时。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/fx"
)

type Config struct {
	Addr      string
	FailAt    string
	SlowStop  time.Duration
	IgnoreCtx bool
}

var logger = log.New(os.Stdout, "", log.Ltime|log.Lmicroseconds)

func logf(format string, args ...any) { logger.Printf(format, args...) }

// DB 是最底层资源：先启动、最后关。
type DB struct{ cfg Config }

func newDB(lc fx.Lifecycle, cfg Config) *DB {
	db := &DB{cfg: cfg}
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			logf("start db")
			if cfg.FailAt == "db" {
				return errors.New("db: 连接串错误")
			}
			return nil
		},
		OnStop: func(context.Context) error {
			logf("stop db")
			return nil
		},
	})
	return db
}

// Store 依赖 DB：所以它的钩子注册在 DB 之后。
type Store struct {
	cfg Config
	db  *DB
}

func newStore(lc fx.Lifecycle, cfg Config, db *DB) *Store {
	s := &Store{cfg: cfg, db: db}
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			logf("start store (db ready)")
			if cfg.FailAt == "store" {
				return errors.New("store: 迁移版本不匹配")
			}
			return nil
		},
		OnStop: func(context.Context) error {
			logf("stop store")
			return nil
		},
	})
	return s
}

// HTTPServer 依赖 Store：注册顺序最后，退出时最先关。
type HTTPServer struct {
	cfg Config
	srv *http.Server
	ln  net.Listener
}

func newHTTPServer(lc fx.Lifecycle, cfg Config, s *Store) *HTTPServer {
	h := &HTTPServer{cfg: cfg}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	h.srv = &http.Server{Handler: mux}

	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			if cfg.FailAt == "http" {
				return errors.New("http: 健康检查地址非法")
			}
			ln, err := net.Listen("tcp", cfg.Addr)
			if err != nil {
				return fmt.Errorf("http listen %s: %w", cfg.Addr, err)
			}
			h.ln = ln
			go func() {
				if err := h.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
					logf("http serve error: %v", err)
				}
			}()
			logf("start http listen=%s", cfg.Addr)
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logf("stop http begin")
			if cfg.SlowStop > 0 {
				if cfg.IgnoreCtx {
					time.Sleep(cfg.SlowStop) // 不尊重 ctx：StopTimeout 拦不住
				} else {
					select {
					case <-time.After(cfg.SlowStop):
					case <-ctx.Done():
						logf("stop http ctx done: %v", ctx.Err())
						return ctx.Err() // 尊重 ctx：fx.StopTimeout 生效
					}
				}
			}
			err := h.srv.Shutdown(ctx)
			logf("stop http done (err=%v)", err)
			return err
		},
	})
	return h
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18088", "HTTP 监听地址")
	failAt := flag.String("fail-at", "", "演示启动失败：db/store/http")
	slowStop := flag.Duration("slow-stop", 0, "演示退出卡住：http OnStop 额外睡多久")
	ignoreCtx := flag.Bool("ignore-ctx", false, "http OnStop 无视 ctx（演示 StopTimeout 失效）")
	stopTimeout := flag.Duration("stop-timeout", 300*time.Millisecond, "fx.StopTimeout，退出总预算")
	flag.Parse()

	cfg := Config{Addr: *addr, FailAt: *failAt, SlowStop: *slowStop, IgnoreCtx: *ignoreCtx}
	app := fx.New(
		fx.NopLogger,
		fx.StopTimeout(*stopTimeout),
		fx.Supply(cfg),
		fx.Provide(newDB, newStore, newHTTPServer),
		fx.Invoke(func(*HTTPServer) {}),
	)
	if err := app.Err(); err != nil {
		logf("fx build failed: %v", err)
		os.Exit(1)
	}

	if err := app.Start(context.Background()); err != nil {
		logf("start failed: %v", err)
		logf("exit code 1")
		os.Exit(1)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	logf("received %s, calling app.Stop (stop-timeout=%s)", sig, *stopTimeout)

	// 注意：fx.StopTimeout 只被 app.Run() 自动使用；手动调 app.Stop 时要自己传带超时的 ctx，
	// 否则退出会无限等待。这里按 -stop-timeout 复刻 app.Run 的行为。
	ctx, cancel := context.WithTimeout(context.Background(), *stopTimeout)
	defer cancel()
	if err := app.Stop(ctx); err != nil {
		logf("stop failed: %v", err)
		time.Sleep(50 * time.Millisecond) // 演示用：等尊重 ctx 的 hook 把收尾日志打出来
		logf("exit code 1")
		os.Exit(1)
	}
	logf("stopped cleanly, exit code 0")
}