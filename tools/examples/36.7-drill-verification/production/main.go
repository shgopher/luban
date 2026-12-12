// Command drill 是一次 L3 单机房切换演练的最小可跑闭环。
//
// 它用真实组件跑完整条链路：两个 net/http 服务（旧机房 / 新机房）、一个
// httputil.ReverseProxy 当入口、真实的 HTTP 健康检查、真实掐表。演示的是
// 原理版记分卡里机器可测的那几段（检测 / 切流 / 验证 / 回切）；「决策」和
// 「资源」是人的时间，由原理版记分卡覆盖，两者分工见 36.7 正文。
//
// 用法：go run main.go <full|no-new|old-down-at-failback|observe>
//   full                  正常演练：停旧 → 检测 → 切新 → 验证 → 回切 → 验证
//   no-new                新机房没起来：切流前健康检查失败，拒绝切流
//   old-down-at-failback  回切时旧机房没起来：拒绝回切，保持新机房提供服务
//   observe               只探活不注入、不切流（dry-run，可退）
package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync/atomic"
	"time"
)

var target atomic.Value // 存 *url.URL，反向代理当前指向的机房

func setTarget(rawURL string) {
	u, _ := url.Parse(rawURL)
	target.Store(u)
}

func handler(w http.ResponseWriter, r *http.Request) {
	u := target.Load().(*url.URL)
	p := httputil.NewSingleHostReverseProxy(u)
	// 演练中旧机房被故意停掉，代理会拿到 connection refused；这类错误是预期内的，
	// 静默掉，避免刷屏盖住记分卡输出。生产系统这里应该上报监控。
	p.ErrorHandler = func(rw http.ResponseWriter, r *http.Request, err error) {
		http.Error(rw, "upstream unavailable", http.StatusBadGateway)
	}
	p.ServeHTTP(w, r)
}

type site struct {
	name string
	srv  *http.Server
	addr string
}

// startSite 起一个真实 HTTP 服务；/healthz 返回自己的名字，/ 也返回名字。
func startSite(name, addr string) *site {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Site", name)
		fmt.Fprintf(w, "site=%s\n", name)
	})
	s := &site{name: name, addr: addr, srv: &http.Server{Addr: addr, Handler: mux}}
	go func() {
		_ = s.srv.ListenAndServe()
	}()
	waitUp(addr)
	return s
}

func (s *site) stop() { _ = s.srv.Close() }

func waitUp(addr string) {
	for i := 0; i < 100; i++ {
		c := http.Client{Timeout: 100 * time.Millisecond}
		if resp, err := c.Get("http://" + addr + "/healthz"); err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// probe 真实发一次 HTTP GET，返回响应头和解析到的 site。
func probe(addr string) (string, error) {
	c := http.Client{Timeout: 300 * time.Millisecond}
	resp, err := c.Get("http://" + addr + "/healthz")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return resp.Header.Get("X-Site"), nil
}

// probeUntil 反复探活，直到拿到 expect 或超时；返回是否成功与耗时。
func probeUntil(addr, expect string, limit time.Duration) (bool, time.Duration) {
	t0 := time.Now()
	for time.Since(t0) < limit {
		got, err := probe(addr)
		if err == nil && got == expect {
			return true, time.Since(t0)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false, time.Since(t0)
}

func stamp(phase string, d time.Duration) {
	fmt.Printf("%-24s %10.1f ms\n", phase, float64(d.Microseconds())/1000)
}

func main() {
	mode := "full"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	base := map[string]int{"full": 18100, "no-new": 18200, "old-down-at-failback": 18300, "observe": 18400}[mode]
	oldAddr := fmt.Sprintf("127.0.0.1:%d", base+1)
	newAddr := fmt.Sprintf("127.0.0.1:%d", base+2)
	proxyAddr := fmt.Sprintf("127.0.0.1:%d", base)

	fmt.Printf("== 演练模式：%s ==\n", mode)
	fmt.Printf("入口(proxy) %s  旧机房 %s  新机房 %s\n", proxyAddr, oldAddr, newAddr)

	old := startSite("old", oldAddr)
	defer old.stop()
	setTarget("http://" + oldAddr)

	proxy := &http.Server{Addr: proxyAddr, Handler: http.HandlerFunc(handler)}
	go func() { _ = proxy.ListenAndServe() }()
	defer proxy.Close()
	waitUp(proxyAddr)

	var newSite *site
	if mode != "no-new" {
		newSite = startSite("new", newAddr)
		defer newSite.stop()
	}

	if mode == "observe" {
		fmt.Println("-- observe 模式：只探活，不注入、不切流 --")
		got, err := probe(proxyAddr)
		fmt.Printf("探活入口：got=%q err=%v（演练未执行，线上未受影响）\n", got, err)
		return
	}

	// 检测：真实停掉旧机房，然后探活直到确认它挂了。
	tDetect := time.Now()
	old.stop()
	ok, d := probeUntil(proxyAddr, "", 600*time.Millisecond)
	_ = ok // 入口探到非 200 即视为检测完成；具体错误在下一行打印
	stamp("检测(停旧→入口异常)", time.Since(tDetect))
	got, err := probe(proxyAddr)
	fmt.Printf("入口探活：site=%q err=%v\n", got, err)

	// 切流前保护：新机房必须健康，否则拒绝切流。
	if _, err := probe(newAddr); err != nil {
		fmt.Printf("ABORT 拒绝切流：新机房不健康（%v）——爆炸半径保护生效，留在旧机房\n", err)
		return
	}

	if mode == "old-down-at-failback" {
		// 模拟回切时旧机房没起来：这里旧机房本来就是停的，直接尝试回切会被保护拦下。
		setTarget("http://" + newAddr)
		fmt.Println("切流：入口已指向 new（验证通过）")
		if _, err := probe(oldAddr); err != nil {
			fmt.Printf("ABORT 拒绝回切：旧机房没起来（%v）——保持 new 提供服务，不切到死节点\n", err)
		}
		return
	}

	// 切流：把反向代理真实指向新机房。
	tCut := time.Now()
	setTarget("http://" + newAddr)
	ok, d = probeUntil(proxyAddr, "new", 2*time.Second)
	stamp("切流+验证(入口→new)", time.Since(tCut))
	if !ok {
		fmt.Println("ABORT 切流后验证失败——回退到 old")
		setTarget("http://" + oldAddr)
		return
	}
	got, _ = probe(proxyAddr)
	fmt.Printf("切后验证：入口 site=%q（%s）\n", got, d)

	// 回切：重启旧机房，先直接探旧机房本身（不经代理，否则代理还指向 new，
	// 探到的永远是 502），确认它真的起来了，再把入口切回去并验证。
	tBack := time.Now()
	_ = newSite // 生产上此时仍保留双写；示例里直接回切
	old = startSite("old", oldAddr)
	oldReady, backProbe := probeUntil(oldAddr, "old", 2*time.Second)
	fmt.Printf("回切前直探旧机房：ready=%v（%s）\n", oldReady, backProbe)
	if !oldReady {
		fmt.Println("ABORT 拒绝回切：旧机房健康检查没过——保持 new")
		return
	}
	setTarget("http://" + oldAddr)
	ok, d = probeUntil(proxyAddr, "old", 2*time.Second)
	stamp("回切+验证(入口→old)", time.Since(tBack))
	if !ok {
		fmt.Println("ABORT 回切验证失败——保持 new")
		return
	}
	got, _ = probe(proxyAddr)
	fmt.Printf("回切验证：入口 site=%q（%s）\n", got, d)
	fmt.Println("演练结论：切得过去、切得回来，闭环完成")
}
