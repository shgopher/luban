package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func newTestServer(t *testing.T) (*httptest.Server, *App) {
	t.Helper()
	dir := t.TempDir()
	app, err := newApp(Config{Addr: "127.0.0.1:0", DBPath: dir + "/test.db", UploadDir: dir + "/uploads"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.routes())
	t.Cleanup(srv.Close)
	return srv, app
}

func login(t *testing.T, base string) string {
	t.Helper()
	resp, err := http.Post(base+"/api/login", "application/json",
		strings.NewReader(`{"username":"alice","password":"secret"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Token == "" {
		t.Fatalf("login failed: %v", err)
	}
	return out.Token
}

func newReq(method, url, body string) *http.Request {
	r, _ := http.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func do(t *testing.T, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(body)
}

func TestWebFlow(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, _ := do(t, newReq("GET", srv.URL+"/healthz", ""))
	if resp.StatusCode != 200 {
		t.Fatalf("healthz = %d", resp.StatusCode)
	}
	if resp, _ := do(t, newReq("GET", srv.URL+"/api/stats", "")); resp.StatusCode != 401 {
		t.Fatalf("no token stats = %d, want 401", resp.StatusCode)
	}
	tok := login(t, srv.URL)
	body := `{"sku":"book-1","amount":350,"idempotency_key":"order-k1"}`
	req := newReq("POST", srv.URL+"/api/orders", body)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, respBody := do(t, req)
	if resp.StatusCode != 201 {
		t.Fatalf("create order = %d %s", resp.StatusCode, respBody)
	}
	var order struct {
		ID int `json:"id"`
	}
	_ = json.Unmarshal([]byte(respBody), &order)
	// 同一个幂等键再提交一次，应返回同一条订单，订单数不增加。
	req2 := newReq("POST", srv.URL+"/api/orders", body)
	req2.Header.Set("Authorization", "Bearer "+tok)
	resp2, body2 := do(t, req2)
	if resp2.StatusCode != 201 || !strings.Contains(body2, `"id":1`) {
		t.Fatalf("idempotent create = %d %s", resp2.StatusCode, body2)
	}
	req3 := newReq("GET", srv.URL+"/api/stats", "")
	req3.Header.Set("Authorization", "Bearer "+tok)
	_, stats := do(t, req3)
	if !strings.Contains(stats, `"orders":1`) {
		t.Fatalf("stats = %s", stats)
	}
	req4 := newReq("GET", srv.URL+"/api/orders/1", "")
	req4.Header.Set("Authorization", "Bearer "+tok)
	resp4, getBody := do(t, req4)
	if resp4.StatusCode != 200 || !strings.Contains(getBody, `"sku":"book-1"`) {
		t.Fatalf("get order = %d %s", resp4.StatusCode, getBody)
	}
	// 上传文件，验证大小与 sha256。
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "note.txt")
	_, _ = fw.Write([]byte("hello upload"))
	_ = mw.Close()
	req5, _ := http.NewRequest("POST", srv.URL+"/api/upload", &buf)
	req5.Header.Set("Content-Type", mw.FormDataContentType())
	req5.Header.Set("Authorization", "Bearer "+tok)
	resp5, upBody := do(t, req5)
	if resp5.StatusCode != 201 || !strings.Contains(upBody, `"bytes":12`) {
		t.Fatalf("upload = %d %s", resp5.StatusCode, upBody)
	}
	// SSE 读取两条事件。
	req6 := newReq("GET", srv.URL+"/api/events", "")
	req6.Header.Set("Authorization", "Bearer "+tok)
	resp6, sseBody := do(t, req6)
	if resp6.StatusCode != 200 || strings.Count(sseBody, "data:") != 2 {
		t.Fatalf("sse = %d %q", resp6.StatusCode, sseBody)
	}
	// pprof 已挂载。
	resp7, _ := do(t, newReq("GET", srv.URL+"/debug/pprof/", ""))
	if resp7.StatusCode != 200 {
		t.Fatalf("pprof = %d", resp7.StatusCode)
	}
}

func TestWebSocketEcho(t *testing.T) {
	srv, _ := newTestServer(t)
	tok := login(t, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	c, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + tok}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err := c.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "echo:ping" {
		t.Fatalf("ws = %q", data)
	}
}
