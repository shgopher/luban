package main
import ("fmt"; "net/http"; "net/http/httptest"; "net/http/httputil"; "net/url"; "strings")

// 原理版：34 行复现「去前缀 → 重建 XFF → 剥 hop-by-hop → 回写 Location」。需要 Go 1.20+。
func main() {
  up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    if r.URL.Path == "/login" { w.Header().Set("Location", "http://users.internal/login"); w.WriteHeader(302); return }
    fmt.Printf("  upstream path=%s xff=%s debug=%q\n", r.URL.Path, r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Debug"))
  }))
  u, _ := url.Parse(up.URL)
  p := httputil.NewSingleHostReverseProxy(u)
  p.Director = nil // Rewrite 与 Director 只能留一个
  p.Rewrite = func(pr *httputil.ProxyRequest) {
    pr.SetURL(u); pr.SetXForwarded() // 右端是代理刚写入的客户端 IP
    if x := pr.In.Header.Get("X-Forwarded-For"); x != "" { pr.Out.Header.Set("X-Forwarded-For", x+", "+pr.Out.Header.Get("X-Forwarded-For")) }
  }
  p.ModifyResponse = func(r *http.Response) error { r.Header.Set("Location", strings.TrimPrefix(r.Header.Get("Location"), "http://users.internal")); return nil }
  front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    u2 := *r.URL; u2.Path = strings.TrimPrefix(r.URL.Path, "/api") // 按路径段边界去前缀
    r2 := r.Clone(r.Context()); r2.URL = &u2
    p.ServeHTTP(w, r2) // ReverseProxy 按 Connection 令牌剥掉 X-Debug
  }))
  c := front.Client()
  c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
  fmt.Println("输入：X-Forwarded-For: 8.8.8.8，Connection: X-Debug，X-Debug: 1")
  for _, path := range []string{"/api/users/1", "/api/login"} {
    req, _ := http.NewRequest("GET", front.URL+path, nil)
    req.Header.Set("X-Forwarded-For", "8.8.8.8"); req.Header.Set("Connection", "X-Debug"); req.Header.Set("X-Debug", "1")
    resp, err := c.Do(req)
    if err != nil { fmt.Println(path, "ERR", err); continue }
    if loc := resp.Header.Get("Location"); loc != "" { fmt.Printf("%s -> %d Location=%s\n", path, resp.StatusCode, loc) } else { fmt.Printf("%s -> %d\n", path, resp.StatusCode) }
    resp.Body.Close()
  }
}
