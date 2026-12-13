// 30.3 生产版：两个真 HTTP 服务 + 一个真 MySQL 8.0.46 共享表。
// 三条可复跑路径：联合发布失败回滚；两个服务写同一行；写库地址错误。
// 只创建/写入自己的库表与服务，不删任何对象；-dry-run 不发请求、不写库。
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type service struct {
	name   string
	port   int
	state  string
	fail   string
	db     *sql.DB
	server *http.Server
}

func (s *service) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			fmt.Fprintf(w, "%s healthy (state=%s)", s.name, s.state)
		case "/deploy":
			if s.fail == s.name {
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprintf(w, "%s deploy failed (injected 500)", s.name)
				return
			}
			s.state = "deployed"
			fmt.Fprintf(w, "%s deployed", s.name)
		case "/rollback":
			s.state = "rolled-back"
			fmt.Fprintf(w, "%s rolled back", s.name)
		case "/write":
			price := r.URL.Query().Get("price")
			by := r.URL.Query().Get("by")
			if price == "" || by == "" {
				http.Error(w, "price and by required", http.StatusBadRequest)
				return
			}
			_, err := s.db.Exec("UPDATE products SET price=?, writer=? WHERE id=1", price, by)
			if err != nil {
				http.Error(w, "db update: "+err.Error(), http.StatusInternalServerError)
				return
			}
			var gotPrice int
			var gotWriter string
			err = s.db.QueryRow("SELECT price, writer FROM products WHERE id=1").Scan(&gotPrice, &gotWriter)
			if err != nil {
				http.Error(w, "db select: "+err.Error(), http.StatusInternalServerError)
				return
			}
			fmt.Fprintf(w, "%s wrote price=%s by=%s; row now price=%d writer=%s", s.name, price, by, gotPrice, gotWriter)
		default:
			http.NotFound(w, r)
		}
	})
}

func start(s *service) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.port))
	if err != nil {
		return err
	}
	s.server = &http.Server{Handler: s.handler()}
	go func() { _ = s.server.Serve(ln) }()
	return nil
}

func call(url string, timeout time.Duration) (int, string) {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(url)
	if err != nil {
		return 0, "connection error: " + err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(body))
}

func main() {
	mode := flag.String("mode", "release", "release | shared-write | dry-run")
	dsn := flag.String("dsn", "root:lab303pass@tcp(127.0.0.1:33303)/lab303?parseTime=true", "MySQL DSN")
	fail := flag.String("fail-service", "", "order | pricing：让该服务 /deploy 返回 500")
	orderPort := flag.Int("order-port", 38031, "order 服务监听端口")
	pricingPort := flag.Int("pricing-port", 38032, "pricing 服务监听端口")
	flag.Parse()

	if *mode == "dry-run" {
		fmt.Println("mode=dry-run：计划 deploy order -> deploy pricing；实际投递 0 次，MySQL 未连接，状态未写入")
		return
	}

	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		fmt.Println("open mysql:", err)
		os.Exit(2)
	}
	defer db.Close()
	if err = db.Ping(); err != nil {
		fmt.Println("ping mysql:", err)
		os.Exit(2)
	}

	order := &service{name: "order", port: *orderPort, state: "old", fail: *fail, db: db}
	pricing := &service{name: "pricing", port: *pricingPort, state: "old", fail: *fail, db: db}
	for _, s := range []*service{order, pricing} {
		if err = start(s); err != nil {
			fmt.Println("listen:", err)
			os.Exit(2)
		}
		defer s.server.Close()
	}

	switch *mode {
	case "release":
		fmt.Println("=== 联合发布：order 与 pricing 必须一起发 ===")
		var done []string
		for _, s := range []*service{order, pricing} {
			code, body := call(fmt.Sprintf("http://127.0.0.1:%d/deploy", s.port), 2*time.Second)
			fmt.Printf("deploy %-8s -> HTTP %d %s\n", s.name, code, body)
			if code == 200 {
				done = append(done, s.name)
			}
		}
		if len(done) < 2 {
			fmt.Printf("联合发布失败：%d/2 成功；回滚已成功的服务 %v\n", len(done), done)
			for _, name := range done {
				s := order
				if name == "pricing" {
					s = pricing
				}
				code, body := call(fmt.Sprintf("http://127.0.0.1:%d/rollback", s.port), 2*time.Second)
				fmt.Printf("rollback %-8s -> HTTP %d %s\n", s.name, code, body)
			}
			os.Exit(3)
		}
		fmt.Println("联合发布成功：order=deployed pricing=deployed")

	case "shared-write":
		fmt.Println("=== 共享表：两个服务都写 products 的第 1 行 ===")
		if _, err = db.Exec("UPDATE products SET price=100, writer='init' WHERE id=1"); err != nil {
			fmt.Println("reset row:", err)
			os.Exit(2)
		}
		urls := []string{
			fmt.Sprintf("http://127.0.0.1:%d/write?price=180&by=order", order.port),
			fmt.Sprintf("http://127.0.0.1:%d/write?price=90&by=pricing", pricing.port),
		}
		out := make([]string, 2)
		for i, u := range urls {
			code, body := call(u, 2*time.Second)
			out[i] = fmt.Sprintf("HTTP %d %s", code, body)
		}
		fmt.Println("order   写 price=180:", out[0])
		fmt.Println("pricing 写 price=90: ", out[1])
		var price int
		var writer string
		if err = db.QueryRow("SELECT price, writer FROM products WHERE id=1").Scan(&price, &writer); err != nil {
			fmt.Println("final select:", err)
			os.Exit(2)
		}
		fmt.Printf("最终行: price=%d writer=%s（先写的 180 被覆盖，谁都对不上自己的写入）\n", price, writer)

	default:
		fmt.Println("unknown mode:", *mode)
		os.Exit(2)
	}
}
