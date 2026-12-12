// 6.0 Docker 上手的原理版：不用 docker 命令，直接对 Engine 的 unix socket 说 HTTP。
//
// 目的只有一个：把「一条 docker run」拆成看得见的几个请求 ——
// 容器不是被 CLI 变出来的，CLI 只是把这些请求按顺序发了一遍。
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const apiVersion = "v1.56" // Docker 29.9.2 的 Engine API 版本，低版本引擎会拒绝这个前缀
const image = "alpine:3.20"

type client struct{ hc *http.Client }

// newClient：把 HTTP 的「TCP 拨号」换成「unix socket 拨号」。
// Docker daemon 不监听端口，只在这个 socket 上等 HTTP 请求（谁有 socket 读写权，谁就是 root）。
func newClient(sock string) *client {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
	}
	return &client{hc: &http.Client{Transport: tr}}
}

// do：发一个请求，顺带把耗时量出来 —— 后面那张表就是这些数。
func (c *client) do(method, path string, body any) ([]byte, int, time.Duration, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, 0, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://docker/"+apiVersion+path, r)
	if err != nil {
		return nil, 0, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	t0 := time.Now()
	resp, err := c.hc.Do(req)
	cost := time.Since(t0)
	if err != nil {
		return nil, 0, cost, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return out, resp.StatusCode, cost, nil
}

// demux：容器日志不是纯文本，是「8 字节头部 + 正文」一帧一帧拼起来的。
// 头部第 1 字节是流编号（1=stdout，2=stderr），后 4 字节是大端长度。
func demux(r io.Reader) (stdout, stderr string) {
	hdr := make([]byte, 8)
	for {
		if _, err := io.ReadFull(r, hdr); err != nil {
			return
		}
		n := int(binary.BigEndian.Uint32(hdr[4:]))
		buf := make([]byte, n)
		if _, err := io.ReadFull(r, buf); err != nil {
			return
		}
		if hdr[0] == 2 {
			stderr += string(buf)
		} else {
			stdout += string(buf)
		}
	}
}

type inspect struct {
	Id    string
	Image string
	State struct {
		Status     string
		Running    bool
		ExitCode   int
		OOMKilled  bool
		StartedAt  string
		FinishedAt string
	}
}

type change struct {
	Kind int    // 0=改 1=增 2=删
	Path string
}

func main() {
	sock := flag.String("sock", defaultSock(), "docker daemon 的 unix socket")
	flag.Parse()

	c := newClient(*sock)

	fmt.Println("== ① 先敲一下门：daemon 在不在 ==")
	body, code, cost, err := c.do("GET", "/_ping", nil)
	if err != nil {
		fmt.Printf("连不上 %s：%v\n", *sock, err)
		os.Exit(1)
	}
	fmt.Printf("GET  /%s/_ping                      → %d %q  (%s)\n", apiVersion, code, strings.TrimSpace(string(body)), cost.Round(time.Microsecond))

	fmt.Println()
	fmt.Println("== ② 一条 docker run 在 API 上就是这 4 个请求 ==")

	// 第 1 个：create。把一个「镜像 + 命令 + 配置」变成一条容器记录（此时还没跑）。
	cfg := map[string]any{
		"Image": image,
		"Cmd": []string{"sh", "-c",
			// 写一个文件、分别往 stdout 和 stderr 各说一句、把宿主机名打出来
			"echo 你好，我在容器里 > /tmp/hello.txt; echo 这是 stdout; echo 这是 stderr >&2; hostname"},
	}
	body, code, createCost, err := c.do("POST", "/containers/create", cfg)
	if err != nil || code != 201 {
		fmt.Printf("POST /containers/create            → %d %s (err=%v)\n", code, body, err)
		os.Exit(1)
	}
	var created struct{ Id string }
	json.Unmarshal(body, &created)
	fmt.Printf("POST /%s/containers/create         → %d  id=%s  (%s)\n", apiVersion, code, created.Id[:12], createCost.Round(time.Microsecond))

	// 第 2 个：start。这一步才真正 fork+exec：建 namespace、挂 rootfs、起进程。
	body, code, startCost, err := c.do("POST", "/containers/"+created.Id+"/start", nil)
	if err != nil || code != 204 {
		fmt.Printf("POST /containers/{id}/start        → %d %s (err=%v)\n", code, body, err)
		os.Exit(1)
	}
	fmt.Printf("POST /%s/containers/{id}/start     → %d（204 = 成功且没有响应体）  (%s)\n", apiVersion, code, startCost.Round(time.Microsecond))

	// 第 3 个：等它结束（attach 日志也行，这里用 logs 一次性取回）。
	time.Sleep(300 * time.Millisecond)
	logPath := fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1", created.Id)
	req, _ := http.NewRequest("GET", "http://docker/"+apiVersion+logPath, nil)
	t0 := time.Now()
	resp, err := c.hc.Do(req)
	if err != nil {
		fmt.Println("取日志失败：", err)
		os.Exit(1)
	}
	stdout, stderr := demux(resp.Body)
	resp.Body.Close()
	logCost := time.Since(t0)
	fmt.Printf("GET  /%s/containers/{id}/logs      → %d  (%s)\n", apiVersion, resp.StatusCode, logCost.Round(time.Microsecond))
	fmt.Printf("     stdout 帧：%q\n", strings.TrimSpace(stdout))
	fmt.Printf("     stderr 帧：%q\n", strings.TrimSpace(stderr))

	// 第 4 个：inspect。退出码、OOM、起止时间都在这里。
	body, code, _, _ = c.do("GET", "/containers/"+created.Id+"/json", nil)
	var ins inspect
	json.Unmarshal(body, &ins)
	// 第 5 个（可选）：change 列表 = docker diff，可写层里多了什么一眼看见。
	var changes []change
	body, _, _, _ = c.do("GET", "/containers/"+created.Id+"/changes", nil)
	json.Unmarshal(body, &changes)

	fmt.Println()
	fmt.Println("== ③ 容器停止后还剩什么 ==")
	fmt.Printf("State: status=%s exitcode=%d oom=%v\n", ins.State.Status, ins.State.ExitCode, ins.State.OOMKilled)
	names := map[int]string{0: "改", 1: "增", 2: "删"}
	for _, ch := range changes {
		fmt.Printf("可写层 %s：%s\n", names[ch.Kind], ch.Path)
	}

	fmt.Println()
	fmt.Println("== ④ 谁快谁慢（同一台机器，各测一次）==")
	type row struct {
		name string
		cost time.Duration
	}
	rows := []row{{"create（准备 rootfs、写容器记录）", createCost}, {"start（建 namespace、exec 进程）", startCost}, {"logs（取回输出）", logCost}}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].cost > rows[j].cost })
	for _, r := range rows {
		fmt.Printf("%-34s %8.1fms\n", r.name, float64(r.cost.Microseconds())/1000)
	}

	// 收尾：删掉容器。可写层里的 /tmp/hello.txt 随之消失 —— 它从来没进过镜像。
	_, code, _, _ = c.do("DELETE", "/containers/"+created.Id+"?force=1", nil)
	fmt.Printf("\nDELETE /%s/containers/{id}          → %d\n", apiVersion, code)
}

func defaultSock() string {
	if v := os.Getenv("DOCKER_HOST"); strings.HasPrefix(v, "unix://") {
		return strings.TrimPrefix(v, "unix://")
	}
	home, err := os.UserHomeDir()
	if err == nil {
		p := filepath.Join(home, ".docker", "run", "docker.sock") // Docker Desktop (macOS/Windows)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if _, err := os.Stat("/var/run/docker.sock"); errors.Is(err, nil) {
		return "/var/run/docker.sock" // Linux 原生安装
	}
	return "/var/run/docker.sock"
}
