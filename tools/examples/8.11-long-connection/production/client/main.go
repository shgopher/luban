package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const fixedKey = "dGhlIHNhbXBsZSBub25jZQ==" // RFC 6455 示例密钥，让回显可逐字对拍

func dial(port int, token string, last int) (*websocket.Conn, int) {
	url := fmt.Sprintf("ws://127.0.0.1:%d/ws?token=%s&last=%d", port, token, last)
	c, resp, err := (&websocket.Dialer{HandshakeTimeout: 3 * time.Second}).Dial(url, nil)
	if err != nil {
		if resp != nil {
			return nil, resp.StatusCode
		}
		return nil, -1
	}
	return c, 101
}

func rawHandshake() {
	c, err := net.Dial("tcp", "127.0.0.1:8080")
	if err != nil {
		fmt.Println("RAW_DIAL_FAIL")
		return
	}
	defer c.Close()
	req := "GET /ws?token=t-811&last=8 HTTP/1.1\r\nHost: 127.0.0.1\r\n" +
		"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + fixedKey + "\r\nSec-WebSocket-Version: 13\r\n\r\n"
	_, _ = c.Write([]byte(req))
	br := bufio.NewReader(c)
	for i := 0; i < 8; i++ {
		line, _ := br.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "HTTP/") || strings.HasPrefix(line, "Sec-WebSocket-Accept:") ||
			strings.HasPrefix(line, "Upgrade:") || strings.HasPrefix(line, "Connection:") {
			fmt.Println("RAW", line)
		}
		if line == "" {
			break
		}
	}
}

func readText(c *websocket.Conn, n int, resume bool) {
	for i := 0; i < n; i++ {
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, msg, err := c.ReadMessage()
		if err != nil {
			fmt.Println("READ_FAIL")
			return
		}
		text := string(msg)
		if resume && text == "seq:4" {
			fmt.Println("DROP_DUP seq=4")
		} else if resume {
			fmt.Println("RESUME", text)
		} else {
			fmt.Println("RECV", text)
		}
	}
}

func main() {
	mode := "good"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "raw":
		rawHandshake()
	case "badproxy":
		_, code := dial(8081, "t-811", 0)
		fmt.Printf("HANDSHAKE_FAIL status=%d\n", code)
	case "badtoken":
		_, code := dial(8080, "bad", 0)
		fmt.Printf("HANDSHAKE_FAIL status=%d\n", code)
	case "rollback":
		c, code := dial(8080, "t-811", 8)
		fmt.Printf("ROLLBACK status=%d\n", code)
		if c != nil {
			_ = c.Close()
		}
	default:
		c, code := dial(8080, "t-811", 0)
		fmt.Printf("HANDSHAKE status=%d\n", code)
		if c == nil {
			return
		}
		c.SetPingHandler(func(appData string) error {
			fmt.Println("PING", appData)
			return c.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(time.Second))
		})
		readText(c, 4, false)
		_ = c.UnderlyingConn().Close() // 不发 Close 帧：模拟 NAT/LB 静默丢连接
		fmt.Println("SILENT_CLOSE 模拟中间设备静默断链")
		time.Sleep(1300 * time.Millisecond)
		c2, code2 := dial(8080, "t-811", 3)
		fmt.Printf("RECONNECT status=%d last=3\n", code2)
		if c2 == nil {
			return
		}
		readText(c2, 5, true)
		_ = c2.WriteMessage(websocket.TextMessage, []byte("hb:9"))
		for i := 0; i < 3; i++ {
			_ = c2.SetReadDeadline(time.Now().Add(3 * time.Second))
			_, msg, err := c2.ReadMessage()
			if err == nil && string(msg) == "ack:9" {
				fmt.Println("HEARTBEAT hb=9 ack=9")
				break
			}
		}
		_ = c2.Close()
		fmt.Println("DONE")
	}
}
